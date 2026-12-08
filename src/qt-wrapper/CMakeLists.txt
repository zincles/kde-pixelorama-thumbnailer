cmake_minimum_required(VERSION 3.16)
project(pixelorama_qt_plugin LANGUAGES CXX)

set(CMAKE_CXX_STANDARD 17)
set(CMAKE_CXX_STANDARD_REQUIRED ON)
set(CMAKE_AUTOMOC ON)

find_package(Qt6 REQUIRED COMPONENTS Core Gui)
find_package(Threads REQUIRED)

set(PXO_ARCHIVE "" CACHE FILEPATH "Go C archive for the Pixelorama decoder")
if(NOT EXISTS "${PXO_ARCHIVE}")
    message(FATAL_ERROR "PXO_ARCHIVE must point to the built Go C archive")
endif()
get_filename_component(PXO_INCLUDE_DIR "${PXO_ARCHIVE}" DIRECTORY)

add_library(qpxo MODULE pxo_plugin.cpp)
target_include_directories(qpxo PRIVATE "${PXO_INCLUDE_DIR}" bridge)
target_link_libraries(qpxo PRIVATE Qt6::Gui "${PXO_ARCHIVE}" Threads::Threads ${CMAKE_DL_LIBS})
# The Go runtime owns background threads. Keep the plugin mapped for the process lifetime.
target_link_options(qpxo PRIVATE "LINKER:-z,nodelete" "LINKER:--exclude-libs,ALL")
set_target_properties(qpxo PROPERTIES
    LIBRARY_OUTPUT_DIRECTORY "${CMAKE_BINARY_DIR}/plugins/imageformats"
)
