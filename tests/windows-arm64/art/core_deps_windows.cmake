if(NOT ART_CORE_DEPENDENCIES)
  return()
endif()

set(core_deps "${ART_CORE_DEPENDENCIES}")
set(EXPAT_BUILD_TOOLS OFF CACHE BOOL "" FORCE)
set(EXPAT_BUILD_EXAMPLES OFF CACHE BOOL "" FORCE)
set(EXPAT_BUILD_TESTS OFF CACHE BOOL "" FORCE)
set(EXPAT_BUILD_DOCS OFF CACHE BOOL "" FORCE)
set(EXPAT_SHARED_LIBS OFF CACHE BOOL "" FORCE)
function(add_art_expat)
  add_subdirectory("${core_deps}/expat" expat EXCLUDE_FROM_ALL)
endfunction()
add_art_expat()

add_library(art_nativehelper STATIC
    "${AOSP_ROOT}/libnativehelper/JNIHelp.c" "${AOSP_ROOT}/libnativehelper/JNIPlatformHelp.c"
    "${AOSP_ROOT}/libnativehelper/JniConstants.c" "${AOSP_ROOT}/libnativehelper/ExpandableString.c"
    "${AOSP_ROOT}/libnativehelper/file_descriptor_jni.c"
    art_android_log_windows.cpp)
target_include_directories(art_nativehelper PUBLIC win_compat)
target_include_directories(art_nativehelper SYSTEM PUBLIC
    "${AOSP_ROOT}/libnativehelper/include_jni" "${AOSP_ROOT}/libnativehelper/include"
    "${AOSP_ROOT}/libnativehelper/include_platform" "${AOSP_ROOT}/libnativehelper/include_platform_header_only"
    "${AOSP_ROOT}/libnativehelper/header_only_include" "${AOSP_ROOT}/system/logging/liblog/include")
target_compile_definitions(art_nativehelper PRIVATE NOMINMAX _CRT_SECURE_NO_WARNINGS)
target_compile_options(art_nativehelper PRIVATE "$<$<COMPILE_LANGUAGE:C>:/W0>")

set(BORINGSSL_ROOT "${core_deps}/boringssl/")
include("${BORINGSSL_ROOT}android-sources.cmake")
add_library(art_boringssl STATIC ${crypto_sources})
target_include_directories(art_boringssl SYSTEM PUBLIC "${BORINGSSL_ROOT}src/include")
target_compile_definitions(art_boringssl PRIVATE OPENSSL_NO_ASM WIN32_LEAN_AND_MEAN _CRT_SECURE_NO_WARNINGS)
target_compile_options(art_boringssl PRIVATE /W0)
target_link_libraries(art_boringssl PUBLIC bcrypt ws2_32)

set(conscrypt_jni "${AOSP_ROOT}/external/conscrypt/common/src/jni/main")
set(conscrypt_overlay "${CMAKE_CURRENT_BINARY_DIR}/conscrypt-windows")
foreach(name compat.h jniutil.h app_data.h)
  set(header "${conscrypt_jni}/include/conscrypt/${name}")
  set_property(DIRECTORY APPEND PROPERTY CMAKE_CONFIGURE_DEPENDS "${header}")
  file(READ "${header}" contents)
  string(REPLACE "typedef long ssize_t;" "#include <BaseTsd.h>\ntypedef SSIZE_T ssize_t;" contents "${contents}")
  string(REPLACE "gJavaVM->AttachCurrentThread(reinterpret_cast<void**>(&env), nullptr)"
    "gJavaVM->AttachCurrentThread(&env, nullptr)" contents "${contents}")
  string(REPLACE "#define _WIN32_WINNT _WIN32_WINNT_WIN8\n#include <ws2ipdef.h>\n#include <ws2tcpip.h>"
    "#include <ws2tcpip.h>" contents "${contents}")
  file(CONFIGURE OUTPUT "${conscrypt_overlay}/conscrypt/${name}" CONTENT "${contents}" @ONLY)
endforeach()
file(GLOB conscrypt_sources CONFIGURE_DEPENDS "${conscrypt_jni}/cpp/conscrypt/*.cc")
set(conscrypt_util "${conscrypt_jni}/cpp/conscrypt/jniutil.cc")
set_property(DIRECTORY APPEND PROPERTY CMAKE_CONFIGURE_DEPENDS "${conscrypt_util}")
file(READ "${conscrypt_util}" contents)
# This Windows DLL runs against the Android FileDescriptor layout.
string(REPLACE "fileDescriptorClass, \"fd\", \"I\"" "fileDescriptorClass, \"descriptor\", \"I\"" contents "${contents}")
file(CONFIGURE OUTPUT "${conscrypt_overlay}/jniutil.cc" CONTENT "${contents}" @ONLY)
list(REMOVE_ITEM conscrypt_sources "${conscrypt_util}")
add_library(art_javacrypto SHARED ${conscrypt_sources} "${conscrypt_overlay}/jniutil.cc" ${ssl_sources} art_android_log_windows.cpp)
target_include_directories(art_javacrypto SYSTEM PRIVATE "${conscrypt_overlay}" "${conscrypt_jni}/include"
  "${AOSP_ROOT}/system/logging/liblog/include")
target_compile_definitions(art_javacrypto PRIVATE "JNI_JARJAR_PREFIX=com/android/"
  OPENSSL_NO_ASM NOMINMAX WIN32_LEAN_AND_MEAN _CRT_SECURE_NO_WARNINGS)
target_compile_options(art_javacrypto PRIVATE /W0 /guard:cf /FIwinsock2.h /FIws2tcpip.h)
target_link_libraries(art_javacrypto PRIVATE art_boringssl art_nativehelper)
target_link_options(art_javacrypto PRIVATE /guard:cf /EXPORT:JNI_OnLoad)
set_target_properties(art_javacrypto PROPERTIES OUTPUT_NAME libjavacrypto)

add_library(art_libcore_os STATIC libcore_linux_windows.cpp)
if(EXISTS "${CMAKE_CURRENT_SOURCE_DIR}/generated_libcore_constants.inc")
  target_sources(art_libcore_os PRIVATE libcore_constants_windows.cpp)
endif()
target_link_libraries(art_libcore_os PUBLIC art_nativehelper advapi32)
target_compile_definitions(art_libcore_os PRIVATE NOMINMAX _CRT_SECURE_NO_WARNINGS)

add_executable(art_core_deps_test art_core_deps_test.cpp)
target_link_libraries(art_core_deps_test PRIVATE art_nativehelper expat art_boringssl)
add_test(NAME art_core_deps COMMAND art_core_deps_test)
set_tests_properties(art_core_deps PROPERTIES TIMEOUT 15)
