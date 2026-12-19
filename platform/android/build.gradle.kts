plugins {
    id("com.android.application") version "9.5.3"
}

// 在模拟器上也优先使用本机指令集。仅用 ARM 包时某些转译器无法初始化 Go 运行时。
val arches = mapOf("arm64-v8a" to "arm64", "x86_64" to "amd64")
val abis = providers.gradleProperty("abi").orNull?.let { setOf(it) } ?: arches.keys
require(arches.keys.containsAll(abis)) { "仅支持 arm64-v8a 和 x86_64" }
val appVersion = providers.gradleProperty("appVersion").getOrElse("dev")
val commit = providers.gradleProperty("commit").getOrElse("unknown")
val demo = providers.gradleProperty("demo").orNull == "true"

android {
    namespace = "io.github.wahhheee.aint"
    compileSdk = 37
    ndkVersion = "30.0.16248370"

    defaultConfig {
        applicationId = "io.github.wahhheee.aint"
        minSdk = 31
        targetSdk = 37
        versionCode = providers.gradleProperty("versionCode").getOrElse("1").toInt()
        versionName = appVersion
        ndk {
            // 以显式 ABI 列表限制打包，避免 ndk 自动加入 32 位库。
            abiFilters += listOf("arm64-v8a", "x86_64")
            abiFilters.retainAll(abis)
        }
    }

    buildTypes {
        debug {
            applicationIdSuffix = if (demo) ".demo" else ".debug"
            buildConfigField("boolean", "DEMO", demo.toString())
        }
        release {
            buildConfigField("boolean", "DEMO", "false")
        }
    }
    buildFeatures { buildConfig = true }
    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
    // 模板进程从安装器管理的只读目录启动，不能在可写私有目录释放可执行文件。
    packaging.jniLibs.useLegacyPackaging = true
    abis.forEach { sourceSets["main"].jniLibs.directories.add("build/go/$it") }
}

dependencies {
    implementation("androidx.activity:activity-ktx:1.13.1")
    implementation("androidx.lifecycle:lifecycle-runtime-ktx:2.11.1")
}

val repo = rootDir.resolve("../..").canonicalFile
val toolchain = androidComponents.sdkComponents.ndkDirectory.map { ndk ->
    val host = when {
        System.getProperty("os.name").startsWith("Windows") -> "windows-x86_64"
        System.getProperty("os.name").startsWith("Mac") -> "darwin-x86_64"
        else -> "linux-x86_64"
    }
    ndk.dir("toolchains/llvm/prebuilt/$host/bin")
}

fun goBuild(abi: String, output: String, entry: String, shared: Boolean) = tasks.register<Exec>("build${output.replaceFirstChar { it.uppercase() }}${arches.getValue(abi)}") {
    val goArch = arches.getValue(abi)
    val dest = layout.buildDirectory.file("go/$abi/$abi/lib$output.so").get().asFile
    val info = "github.com/wahhheee/aint/internal/buildinfo"
    val flags = "-s -w -X $info.Version=$appVersion -X $info.Commit=$commit"
    val target = if (goArch == "arm64") "aarch64-linux-android31" else "x86_64-linux-android31"
    val clang = toolchain.get().file(if (System.getProperty("os.name").startsWith("Windows")) "clang.exe" else "clang").asFile
    workingDir(repo)
    environment("GOOS", "android")
    environment("GOARCH", goArch)
    environment("CGO_ENABLED", "1")
    environment("CC", "\"$clang\" --target=$target")
    commandLine("go", "build", "-trimpath", "-tags", "sqlite_fts5", "-ldflags", flags,
        "-buildmode=" + if (shared) "c-shared" else "pie", "-o", dest, "./cmd/$entry")
    // 由 Go 自己追踪源码、嵌入资源和模块变化，避免 Gradle 漏掉作品与模板。
    doFirst {
        check(repo.resolve("web/dist/index.html").isFile) { "请先在仓库根目录运行 task build:web" }
        dest.parentFile.mkdirs()
    }
}

abis.forEach { abi ->
    val engine = goBuild(abi, "aint", "aint-mobile", true)
    val worker = goBuild(abi, "aintworker", "aint-worker", false)
    tasks.named("preBuild") { dependsOn(engine, worker) }
}
