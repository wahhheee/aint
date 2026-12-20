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
val packageName = "io.github.wahhheee.aint"

android {
    namespace = packageName
    compileSdk = 37
    ndkVersion = "30.0.16248370"

    defaultConfig {
        applicationId = packageName
        minSdk = 31
        targetSdk = 37
        versionCode = providers.gradleProperty("versionCode").getOrElse("7").toInt()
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
            resValue("string", "app_name", if (demo) "AINT 演示" else "AINT 调试")
            buildConfigField("boolean", "DEMO", demo.toString())
        }
        release {
            resValue("string", "app_name", "AINT")
            buildConfigField("boolean", "DEMO", "false")
        }
    }
    buildFeatures {
        buildConfig = true
        resValues = true
    }
    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
    // 核心和模板进程从安装器管理的只读目录启动，不能在可写私有目录释放可执行文件。
    packaging.jniLibs.useLegacyPackaging = true
    abis.forEach { sourceSets["main"].jniLibs.directories.add("build/engine/$it") }
}

// 系统会把静态快捷方式的 targetPackage 当作字面值。按变体生成，避免调试包唤起正式版。
abstract class GenerateShortcut : DefaultTask() {
    @get:Input abstract val appId: Property<String>
    @get:InputFile @get:PathSensitive(PathSensitivity.RELATIVE) abstract val template: RegularFileProperty
    @get:OutputDirectory abstract val output: DirectoryProperty

    @TaskAction fun writeResource() {
        val file = output.file("xml/shortcuts.xml").get().asFile
        file.parentFile.mkdirs()
        file.writeText(template.get().asFile.readText().replace("${'$'}{applicationId}", appId.get()))
    }
}

androidComponents.onVariants { variant ->
    val generate = tasks.register<GenerateShortcut>("generate${variant.name.replaceFirstChar { it.uppercase() }}Shortcut") {
        appId.set(variant.applicationId)
        template.set(layout.projectDirectory.file("src/main/shortcuts.xml"))
    }
    variant.sources.res?.addGeneratedSourceDirectory(generate, GenerateShortcut::output)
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

fun goBuild(abi: String) = tasks.register<Exec>("buildEngine${arches.getValue(abi)}") {
    val goArch = arches.getValue(abi)
    val dest = layout.buildDirectory.file("engine/$abi/$abi/libaint.so").get().asFile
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
        "-buildmode=pie", "-o", dest, "./cmd/aint-mobile")
    // 由 Go 自己追踪源码、嵌入资源和模块变化，避免 Gradle 漏掉作品与模板。
    doFirst {
        check(repo.resolve("web/dist/index.html").isFile) { "请先在仓库根目录运行 task build:web" }
        dest.parentFile.mkdirs()
    }
}

abis.forEach { abi ->
    val engine = goBuild(abi)
    tasks.named("preBuild") { dependsOn(engine) }
}
