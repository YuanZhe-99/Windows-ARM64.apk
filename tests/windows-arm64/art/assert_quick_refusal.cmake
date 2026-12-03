execute_process(COMMAND "${PROBE}" refuse RESULT_VARIABLE code ERROR_VARIABLE diagnostic)
if(NOT code STREQUAL "70" OR NOT diagnostic MATCHES "ART_WINDOWS_UNSUPPORTED_QUICK_ENTRY art_quick_proxy_invoke_handler")
  message(FATAL_ERROR "Expected explicit refusal (exit=${code}): ${diagnostic}")
endif()
