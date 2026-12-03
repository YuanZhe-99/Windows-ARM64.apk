if(NOT ART_OPENJDK_VM_IMPORT_LIBRARY OR NOT TARGET art_nativehelper OR NOT TARGET art_dex_core)
  return()
endif()
set(ojluni "${AOSP_ROOT}/libcore/ojluni/src/main/native")
set(zip_overlay "${CMAKE_CURRENT_BINARY_DIR}/openjdk-zip")
foreach(name ZipFile.c zip_util.c zip_util.h Inflater.c)
  set_property(DIRECTORY APPEND PROPERTY CMAKE_CONFIGURE_DEPENDS "${ojluni}/${name}")
  file(READ "${ojluni}/${name}" zip_source)
  # r84's POSIX branch uses the same kind of CRT descriptors as ART's Windows JVM_* functions.
  string(REPLACE "#ifdef WIN32" "#if defined(WIN32) && !defined(_WIN32)" zip_source "${zip_source}")
  string(REPLACE "#define USE_MMAP 1" "/* Windows reads ZIP metadata with position-based I/O. */"
    zip_source "${zip_source}")
  string(REPLACE "zfd = JVM_Open(path, flag, 0);" "zfd = WinArtZipOpen(env, name);" zip_source "${zip_source}")
  string(REPLACE "throwFileNotFoundException(env, name);" "WinArtZipThrowFileNotFound(env, name);"
    zip_source "${zip_source}")
  string(REPLACE "return pread64(zfd, buf, nbytes, offset);" "return WinArtZipRead(zfd, buf, nbytes, offset);"
    zip_source "${zip_source}")
  if(NOT name STREQUAL "zip_util.h")
    string(PREPEND zip_source "#include \"openjdk_zip_windows.h\"\n")
  endif()
  file(CONFIGURE OUTPUT "${zip_overlay}/${name}" CONTENT "${zip_source}" @ONLY)
endforeach()
add_library(art_openjdk SHARED openjdk_entry_windows.cpp openjdk_paths_windows.cpp openjdk_filesystem_windows.cpp
  openjdk_nio_windows.cpp
  "${ojluni}/System.c" "${ojluni}/Runtime.c" "${ojluni}/Float.c" "${ojluni}/Double.c" "${ojluni}/Math.c"
  "${ojluni}/FileDescriptor_md.c" "${ojluni}/Adler32.c" "${ojluni}/CRC32.c"
  "${zip_overlay}/ZipFile.c" "${zip_overlay}/zip_util.c" "${zip_overlay}/Inflater.c"
  "${ojluni}/jdk_internal_misc_VM.cpp" "${ojluni}/jni_util.c" "${ojluni}/jni_util_md.c")
target_link_libraries(art_openjdk PRIVATE art_nativehelper art_dex_core art_boringssl "${ART_OPENJDK_VM_IMPORT_LIBRARY}")
target_include_directories(art_openjdk SYSTEM PRIVATE "${ojluni}")
target_compile_definitions(art_openjdk PRIVATE NOMINMAX _CRT_SECURE_NO_WARNINGS)
target_compile_options(art_openjdk PRIVATE /W0 /guard:cf)
target_link_options(art_openjdk PRIVATE /guard:cf /EXPORT:JNI_OnLoad)
set_target_properties(art_openjdk PROPERTIES OUTPUT_NAME libopenjdk RELEASE_POSTFIX "")
