import groovy.json.JsonSlurper

plugins {
    id("com.android.application")
    id("org.jetbrains.kotlin.android")
}

val appInfo = JsonSlurper().parse(rootProject.file("../internal/appinfo/appinfo.json")) as Map<*, *>
val appVersionName = (appInfo["version"] as String).removePrefix("v")
val appVersionParts = appVersionName.split(".").map { it.toIntOrNull() ?: 0 }
val appVersionCode = appVersionParts.getOrElse(0) { 0 } * 10000 +
    appVersionParts.getOrElse(1) { 0 } * 100 +
    appVersionParts.getOrElse(2) { 0 }

android {
    namespace = "contact.yh.utautts"
    compileSdk = 35
    buildToolsVersion = "35.0.0"

    defaultConfig {
        applicationId = "contact.yh.utautts"
        minSdk = 26
        targetSdk = 35
        versionCode = appVersionCode
        versionName = appVersionName
    }

    buildTypes {
        release {
            isMinifyEnabled = false
        }
    }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
    kotlinOptions {
        jvmTarget = "17"
    }

    sourceSets {
        getByName("main") {
            assets.srcDirs("src/main/assets", "../../build/android-assets")
        }
    }
}

dependencies {
    implementation("androidx.core:core-ktx:1.15.0")
    implementation("androidx.activity:activity-ktx:1.10.1")
    implementation("androidx.webkit:webkit:1.12.1")
    testImplementation("junit:junit:4.13.2")
}
