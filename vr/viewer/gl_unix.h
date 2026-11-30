// Syndicate Wars VR viewer: OpenGL on Linux and macOS.
//
// Their GL libraries (Mesa / GLVND's libGL, macOS's OpenGL framework) give
// the GL 3.3 core functions directly: no loader. GLEW's two names the
// programs call stay, doing nothing.
#pragma once

#if defined(__APPLE__)
#define GL_SILENCE_DEPRECATION 1
#include <OpenGL/gl3.h>
#include <OpenGL/gl3ext.h>
#else
#define GL_GLEXT_PROTOTYPES 1
#include <GL/gl.h>
#include <GL/glext.h>
#endif

#define GLEW_OK 0
static unsigned char glewExperimental = 0;
static inline int glewInit()
{
    (void)glewExperimental;
    return GLEW_OK;
}
