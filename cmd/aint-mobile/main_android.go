// Android 的 JNI 边界。只跨线程传字节，不缓存 JNIEnv、Activity 或 Java 对象引用。
package main

/*
#include <jni.h>

static int size(JNIEnv *env, jbyteArray data) {
    return (*env)->GetArrayLength(env, data);
}

static void readBytes(JNIEnv *env, jbyteArray data, jbyte *out, int size) {
    (*env)->GetByteArrayRegion(env, data, 0, size, out);
}

static jbyteArray makeBytes(JNIEnv *env, jbyte *data, int size) {
    jbyteArray result = (*env)->NewByteArray(env, size);
    if (result && size) (*env)->SetByteArrayRegion(env, result, 0, size, data);
    return result;
}
*/
import "C"

import (
	"context"
	"errors"
	"os"
	"runtime/debug"
	"sync"
	"unsafe"

	"golang.org/x/sys/unix"

	"github.com/wahhheee/aint/internal/app"
	"github.com/wahhheee/aint/internal/native"
	"github.com/wahhheee/aint/internal/pkg/jsonx"
)

func main() {}

func read(env *C.JNIEnv, data C.jbyteArray) []byte {
	n := C.size(env, data)
	b := make([]byte, int(n))
	if n > 0 {
		C.readBytes(env, data, (*C.jbyte)(unsafe.Pointer(&b[0])), n)
	}
	return b
}

func result(env *C.JNIEnv, b []byte) C.jbyteArray {
	return C.makeBytes(env, (*C.jbyte)(unsafe.Pointer(unsafe.SliceData(b))), C.int(len(b)))
}

type document struct {
	id     C.jlong
	bridge *native.Channel
	out    chan []byte
	done   chan struct{}
}

var (
	core     *app.Native
	endpoint *native.Endpoint
	mu       sync.Mutex
	current  *document
)

//export Java_io_github_wahhheee_aint_Engine_start
func Java_io_github_wahhheee_aint_Engine_start(env *C.JNIEnv, _ C.jobject, root, worker, tmp C.jbyteArray, demo C.jboolean) C.jbyteArray {
	if core != nil {
		return result(env, nil)
	}
	if err := os.Setenv("TMPDIR", string(read(env, tmp))); err != nil {
		return result(env, []byte(err.Error()))
	}
	debug.SetMemoryLimit(192 << 20)
	opts := app.Options{DataDir: string(read(env, root)), TemplateWorker: string(read(env, worker)), Sandboxed: true}
	if demo != 0 {
		opts.FakeLLM = "demo"
	}
	var err error
	core, err = app.OpenNative(context.Background(), opts)
	if err != nil {
		return result(env, []byte(err.Error()))
	}
	endpoint = native.New(core)
	return result(env, nil)
}

//export Java_io_github_wahhheee_aint_Engine_isPage
func Java_io_github_wahhheee_aint_Engine_isPage(env *C.JNIEnv, _ C.jobject, url C.jbyteArray) C.jboolean {
	if native.DocumentURL(string(read(env, url))) {
		return 1
	}
	return 0
}

//export Java_io_github_wahhheee_aint_Engine_resource
func Java_io_github_wahhheee_aint_Engine_resource(env *C.JNIEnv, _ C.jobject, url C.jbyteArray) C.jbyteArray {
	r := endpoint.Resource(context.Background(), string(read(env, url)))
	header := jsonx.MustMarshal(map[string]any{
		"status": r.Status, "type": r.Header.Get("Content-Type"),
		"csp": r.Header.Get("Content-Security-Policy"), "cache": r.Header.Get("Cache-Control"),
	})
	header = append(header, '\n')
	return result(env, append(header, r.Data...))
}

//export Java_io_github_wahhheee_aint_Engine_attach
func Java_io_github_wahhheee_aint_Engine_attach(env *C.JNIEnv, _ C.jobject, id C.jlong) {
	mu.Lock()
	defer mu.Unlock()
	if current != nil {
		current.bridge.Close()
		close(current.done)
	}
	d := &document{id: id, done: make(chan struct{}), out: make(chan []byte, 16)}
	d.bridge = endpoint.Connect(func(ctx context.Context, data []byte) {
		select {
		case d.out <- data:
		case <-ctx.Done():
		case <-d.done:
		}
	})
	current = d
}

//export Java_io_github_wahhheee_aint_Engine_detach
func Java_io_github_wahhheee_aint_Engine_detach(env *C.JNIEnv, _ C.jobject, id C.jlong) {
	mu.Lock()
	defer mu.Unlock()
	if current != nil && current.id == id {
		current.bridge.Close()
		close(current.done)
		current = nil
	}
}

func lookup(id C.jlong) *document {
	mu.Lock()
	defer mu.Unlock()
	if current != nil && current.id == id {
		return current
	}
	return nil
}

//export Java_io_github_wahhheee_aint_Engine_post
func Java_io_github_wahhheee_aint_Engine_post(env *C.JNIEnv, _ C.jobject, id C.jlong, data C.jbyteArray) {
	if d := lookup(id); d != nil {
		d.bridge.Receive(read(env, data))
	}
}

//export Java_io_github_wahhheee_aint_Engine_next
func Java_io_github_wahhheee_aint_Engine_next(env *C.JNIEnv, _ C.jobject, id C.jlong) C.jbyteArray {
	if d := lookup(id); d != nil {
		select {
		case data := <-d.out:
			return result(env, data)
		case <-d.done:
		}
	}
	return result(env, nil)
}

//export Java_io_github_wahhheee_aint_Engine_background
func Java_io_github_wahhheee_aint_Engine_background(env *C.JNIEnv, _ C.jobject) {
	core.Background()
}

//export Java_io_github_wahhheee_aint_Engine_document
func Java_io_github_wahhheee_aint_Engine_document(env *C.JNIEnv, _ C.jobject, id C.jlong, action, value C.jbyteArray, fd C.jint) C.jbyteArray {
	body, err := documentFile(id, app.Document{Action: string(read(env, action)), Value: string(read(env, value))}, int(fd))
	reply := map[string]string{"body": body}
	if err != nil {
		reply["error"] = err.Error()
	}
	return result(env, jsonx.MustMarshal(reply))
}

// ParcelFileDescriptor 属于 Kotlin。只操作自己的副本，兼容不支持 seek 的文档提供方。
func documentFile(id C.jlong, d app.Document, fd int) (string, error) {
	if lookup(id) == nil {
		return "", errors.New("页面已关闭")
	}
	if fd >= 0 {
		copyFD, err := unix.FcntlInt(uintptr(fd), unix.F_DUPFD_CLOEXEC, 0)
		if err != nil {
			return "", err
		}
		f := os.NewFile(uintptr(copyFD), "系统文档")
		defer f.Close()
		if d.Action == "preview" {
			d.Input = f
		} else {
			d.Output = f
		}
	}
	return core.Document(endpoint.Session(context.Background()), d)
}
