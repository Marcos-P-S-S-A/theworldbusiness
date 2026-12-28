import java.io.FileInputStream
import java.util.Properties

plugins {
    id("com.android.application")
    // The Flutter Gradle Plugin must be applied after the Android and Kotlin Gradle plugins.
    id("dev.flutter.flutter-gradle-plugin")
}

// Assinatura de release (4.1.1-11): lê android/key.properties (fora do Git) ou as variáveis de
// ambiente ANDROID_KEYSTORE_PATH, ANDROID_KEYSTORE_PASSWORD, ANDROID_KEY_ALIAS e
// ANDROID_KEY_PASSWORD. O caminho do keystore pode ser absoluto ou relativo a app/android/app.
// Sem essas informações o release continua sendo assinado com a chave de debug (apenas para
// testes locais/CI; um AAB assinado em debug não é aceito pelo Google Play).
val propriedadesKeystore = Properties()
val arquivoKeystore = rootProject.file("key.properties")
if (arquivoKeystore.exists()) {
    FileInputStream(arquivoKeystore).use { propriedadesKeystore.load(it) }
}

fun segredo(ambiente: String, propriedade: String): String? =
    (System.getenv(ambiente) ?: propriedadesKeystore.getProperty(propriedade))?.trim()?.takeIf { it.isNotEmpty() }

val caminhoKeystore = segredo("ANDROID_KEYSTORE_PATH", "storeFile")
val senhaKeystore = segredo("ANDROID_KEYSTORE_PASSWORD", "storePassword")
val aliasKeystore = segredo("ANDROID_KEY_ALIAS", "keyAlias")
val senhaChave = segredo("ANDROID_KEY_PASSWORD", "keyPassword")
val temAssinaturaRelease = caminhoKeystore != null && senhaKeystore != null && aliasKeystore != null && senhaChave != null

android {
    namespace = "br.com.theworldbusiness"
    compileSdk = flutter.compileSdkVersion
    ndkVersion = flutter.ndkVersion

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }

    defaultConfig {
        applicationId = "br.com.theworldbusiness"
        // You can update the following values to match your application needs.
        // For more information, see: https://flutter.dev/to/review-gradle-config.
        minSdk = flutter.minSdkVersion
        targetSdk = flutter.targetSdkVersion
        // Uses the version code from pubspec.yaml. When using split APKs, 1000 * ABI_VERSION
        // is added automatically by Flutter. (https://developer.android.com/studio/build/configure-apk-splits#configure-APK-versions)
        // You can force using the value of versionCode by specifying the `-P force-version-code-ignoring-abi=true`
        // flag during build.
        versionCode = flutter.versionCode
        versionName = flutter.versionName
    }

    signingConfigs {
        if (temAssinaturaRelease) {
            create("release") {
                storeFile = file(caminhoKeystore!!)
                storePassword = senhaKeystore
                keyAlias = aliasKeystore
                keyPassword = senhaChave
            }
        }
    }

    buildTypes {
        release {
            signingConfig = if (temAssinaturaRelease) {
                signingConfigs.getByName("release")
            } else {
                // Sem keystore de release configurado: usa a chave de debug para o build não quebrar.
                signingConfigs.getByName("debug")
            }
        }
    }
}

kotlin {
    compilerOptions {
        jvmTarget = org.jetbrains.kotlin.gradle.dsl.JvmTarget.JVM_17
    }
}

flutter {
    source = "../.."
}
