plugins {
    id("com.android.application")
}

android {
    namespace = "com.ssesweb.localmcp"
    compileSdk = 36

    defaultConfig {
        applicationId = "com.ssesweb.localmcp"
        minSdk = 26
        targetSdk = 35
        versionCode = 224
        versionName = "0.2.24-go"
        ndk {
            abiFilters += listOf("arm64-v8a")
        }
    }

    buildTypes {
        release {
            isMinifyEnabled = false
        }
        debug {
            isMinifyEnabled = false
        }
    }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }

    packaging {
        jniLibs {
            // Ensure liblocalmcp.so is extracted to nativeLibraryDir with execute permission (Android 10+ W^X compliant).
            useLegacyPackaging = true
        }
    }
}

dependencies {
    val shizukuVersion = "13.1.5"
    implementation("dev.rikka.shizuku:api:$shizukuVersion")
    implementation("dev.rikka.shizuku:provider:$shizukuVersion")
    implementation("com.google.mlkit:text-recognition-chinese:16.0.1")
}
