// Syndicate Wars VR viewer: includes, logging.
#pragma once

#define WIN32_LEAN_AND_MEAN
#include <windows.h>
#include <unknwn.h> // openxr_platform.h needs IUnknown
#include <GL/glew.h>
#include <SDL2/SDL.h>

#define XR_USE_PLATFORM_WIN32
#define XR_USE_GRAPHICS_API_OPENGL
#include <openxr/openxr.h>
#include <openxr/openxr_platform.h>

#include <glm/glm.hpp>
#include <glm/gtc/matrix_transform.hpp>
#include <glm/gtc/quaternion.hpp>
#include <glm/gtc/type_ptr.hpp>

#include <algorithm>
#include <atomic>
#include <cmath>
#include <condition_variable>
#include <deque>
#include <functional>
#include <memory>
#include <mutex>
#include <thread>
#include <cstdarg>
#include <cstdio>
#include <cstring>
#include <string>
#include <unordered_map>
#include <vector>

extern "C" {
#include "swcore.h"
#include "swview.h"
}

// The log: to stderr, to the file of --log FILE (the launcher gives one per
// run), and its last lines kept for the snapshots (snapshot.h). Both
// threads (the viewer's, the game's) write to it.
struct LogSink {
    std::mutex mu;
    FILE *file = nullptr;
    std::deque<std::string> recent;
    static constexpr size_t kRecent = 2000;
};
inline LogSink g_log;

static void logf(const char *fmt, ...)
{
    char buf[2048];
    va_list ap;
    va_start(ap, fmt);
    vsnprintf(buf, sizeof(buf), fmt, ap);
    va_end(ap);
    std::lock_guard<std::mutex> lk(g_log.mu);
    fputs(buf, stderr);
    fputc('\n', stderr);
    fflush(stderr);
    if (g_log.file) {
        fputs(buf, g_log.file);
        fputc('\n', g_log.file);
        fflush(g_log.file);
    }
    g_log.recent.emplace_back(buf);
    if (g_log.recent.size() > LogSink::kRecent)
        g_log.recent.pop_front();
}

/** --log FILE: the log goes there too, from now on. */
static void log_to_file(const char *path)
{
    FILE *f = fopen(path, "w");
    {
        std::lock_guard<std::mutex> lk(g_log.mu);
        if (g_log.file)
            fclose(g_log.file);
        g_log.file = f;
    }
    if (!f)
        logf("cannot write the log to %s", path);
}

/** The log's last lines, one per line. */
static std::string log_recent()
{
    std::lock_guard<std::mutex> lk(g_log.mu);
    std::string s;
    for (const std::string &l : g_log.recent) {
        s += l;
        s += '\n';
    }
    return s;
}
