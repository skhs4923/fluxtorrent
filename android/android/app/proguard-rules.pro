# Keep all libtorrent4j Java, SWIG, alert, and JNI callback classes/methods intact.
# R8 stripping SwigDirector_* methods causes instant launch crashes (NoSuchMethodError).
-keep class org.libtorrent4j.** { *; }
-keep interface org.libtorrent4j.** { *; }
-keepclassmembers class org.libtorrent4j.** {
    native <methods>;
    <init>(...);
    <methods>;
}
-dontwarn org.libtorrent4j.**

# Keep native methods everywhere
-keepclasseswithmembernames,includedescriptorclasses class * {
    native <methods>;
}

# Keep FluxTorrent Android service, activity, and engine classes
-keep class app.fluxtorrent.fluxtorrent_android.** { *; }
