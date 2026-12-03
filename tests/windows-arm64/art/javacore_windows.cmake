if(NOT TARGET art_libcore_os OR NOT TARGET art_icu_i18n OR NOT TARGET art_dex_core OR
   NOT EXISTS "${CMAKE_CURRENT_SOURCE_DIR}/generated_libcore_constants.inc")
  return()
endif()

set(luni "${AOSP_ROOT}/libcore/luni/src/main/native")
set(luni_sources ExecStrings IcuUtilities JniConstants JniException Register ZipUtilities cbigint
  java_lang_StringToReal java_lang_invoke_MethodHandle java_lang_invoke_VarHandle libcore_math_NativeBN
  libcore_icu_ICU libcore_io_Memory libcore_util_NativeAllocationRegistry org_apache_harmony_xml_ExpatParser
  sun_misc_Unsafe valueOf)
list(TRANSFORM luni_sources PREPEND "${luni}/")
list(TRANSFORM luni_sources APPEND ".cpp")
set_source_files_properties("${luni}/Register.cpp" PROPERTIES COMPILE_DEFINITIONS JNI_OnLoad=R84JavacoreJniOnLoad)
set_source_files_properties("${luni}/org_apache_harmony_xml_ExpatParser.cpp" PROPERTIES COMPILE_DEFINITIONS strtok_r=strtok_s)

add_library(art_javacore SHARED ${luni_sources} javacore_entry_windows.cpp icu_data_windows.cpp test_logging.cpp
  "${LIBBASE}/stringprintf.cpp")
target_link_libraries(art_javacore PRIVATE art_libcore_os art_icu_i18n art_icu_data_stub art_boringssl expat art_dex_core)
target_include_directories(art_javacore SYSTEM PRIVATE "${AOSP_ROOT}/libcore" "${luni}"
  "${AOSP_ROOT}/system/libziparchive/include" "${AOSP_ROOT}/external/googletest/googletest/include")
target_compile_definitions(art_javacore PRIVATE NOMINMAX U_USING_ICU_NAMESPACE=0 _CRT_SECURE_NO_WARNINGS)
target_compile_options(art_javacore PRIVATE /W0 /guard:cf /FIoptional /FIalgorithm)
target_link_options(art_javacore PRIVATE /guard:cf /EXPORT:JNI_OnLoad /EXPORT:JNI_OnUnload)
set_target_properties(art_javacore PROPERTIES OUTPUT_NAME libjavacore RELEASE_POSTFIX "")
