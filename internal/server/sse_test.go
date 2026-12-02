package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/wahhheee/aint/internal/event"
	"github.com/wahhheee/aint/internal/runtime"
)

func TestSaveHeartbeatPreservesCursor(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		bus := event.NewBus(2)
		topic := event.SaveTopic("s")
		cursor := bus.Publish(topic, event.Panels, event.PanelsData{})
		s := &Server{d: Deps{Bus: bus, Runtime: runtime.NewManager(runtime.Deps{Bus: bus})}}
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/", nil)
		w := httptest.NewRecorder()
		go func() {
			if err := s.serveEvents(w, req, topic); err != nil {
				t.Error(err)
			}
		}()
		synctest.Wait()
		time.Sleep(15 * time.Second)
		synctest.Wait()
		cancel()
		synctest.Wait()
		if !strings.HasSuffix(w.Body.String(), "\n\nevent: heartbeat\ndata: {}\n\n") || bus.LastID(topic) != cursor {
			t.Fatalf("快照后的心跳应省略游标并保留业务序号：%q", w.Body.String())
		}
	})
}
