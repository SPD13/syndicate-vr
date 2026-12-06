// Syndicate Wars VR viewer: includes, logging.
#pragma once

#ifdef _WIN32
#define WIN32_LEAN_AND_MEAN
#include <windows.h>
#include <unknwn.h> // openxr_platform.h needs IUnknown
#include <GL/glew.h>
// OpenXR: the headset (Windows only)
#define VR_WITH_XR 1
#define XR_USE_PLATFORM_WIN32
#define XR_USE_GRAPHICS_API_OPENGL
#include <openxr/openxr.h>
#include <openxr/openxr_platform.h>
#else
// Linux, macOS: syndwars-hd only (no headset)
#define VR_WITH_XR 0
#include <unistd.h>
#include "gl_unix.h"
#endif
#include <SDL2/SDL.h>

#include <glm/glm.hpp>
#include <glm/gtc/matrix_transform.hpp>
#include <glm/gtc/quaternion.hpp>
#include <glm/gtc/type_ptr.hpp>

#include <algorithm>
#include <atomic>
#include <chrono>
#include <cmath>
#include <condition_variable>
#include <deque>
#include <filesystem>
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

/** A recording's fixed clock (record.h): when >= 0, now_seconds() returns
 * it, so each frame is the same time of game however long it takes. */
inline double g_fixed_clock = -1;

/** Seconds since the program started (a steady clock). */
static double now_seconds()
{
    if (g_fixed_clock >= 0)
        return g_fixed_clock;
    static const auto start = std::chrono::steady_clock::now();
    return std::chrono::duration<double>(std::chrono::steady_clock::now() - start).count();
}

/** The process's current folder (the game reads its data from there). */
static bool change_dir(const char *dir)
{
#ifdef _WIN32
    return SetCurrentDirectoryA(dir) != 0;
#else
    return chdir(dir) == 0;
#endif
}

/** A path made absolute (the game changes the current folder). */
static std::string absolute_path(const std::string &p)
{
    std::error_code ec;
    std::filesystem::path a = std::filesystem::absolute(p, ec);
    return ec ? p : a.lexically_normal().string();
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
