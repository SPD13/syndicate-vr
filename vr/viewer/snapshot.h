// Syndicate Wars VR viewer: snapshots for bug reports.
//
// Print Screen (the desktop window), or the left controller's centring
// button held a second (the headset), saves into a folder of its own,
// <snapshots>/YYYY-MM-DD_HH-MM-SS/:
//   desktop.png        the desktop window as shown
//   game.png           the game's own frame (its 8-bit screen)
//   vr_left.png, vr_right.png   the headset's eyes (with a headset)
//   state.json         versions, system, options, the game's state
//   world.bin          the world block of that turn (as --dump-block)
//   viewer.log         the log's last lines
//   error.log          the game's own log
// <snapshots> is --snapshot-dir DIR, else SDL's settings folder
// (SyndWarsFX/snapshots). The pictures are read on the GL thread; the
// files are written on a worker thread, into DIR.tmp renamed when done (the
// launcher lists only finished ones). The home folder is written "~".
#pragma once

#include "common.h"
#include "world_source.h"

#include <png.h>
#include <ctime>
#include <filesystem>

#ifndef SWARS_VERSION
#define SWARS_VERSION "dev"
#endif

/** A picture, rows top-down, RGB. */
struct SnapImage {
    std::string name;
    int w = 0, h = 0;
    std::vector<uint8_t> rgb;
};

/** The bound read framebuffer as a picture. */
static SnapImage snap_read_pixels(const char *name, int w, int h)
{
    SnapImage im;
    im.name = name;
    im.w = w;
    im.h = h;
    std::vector<uint8_t> up((size_t)w * h * 3);
    glPixelStorei(GL_PACK_ALIGNMENT, 1);
    glReadPixels(0, 0, w, h, GL_RGB, GL_UNSIGNED_BYTE, up.data());
    im.rgb.resize(up.size());
    for (int y = 0; y < h; y++)
        memcpy(&im.rgb[(size_t)y * w * 3], &up[(size_t)(h - 1 - y) * w * 3], (size_t)w * 3);
    return im;
}

/** A picture from rows bottom-up (GL's order). */
static SnapImage snap_from_gl_rows(const char *name, int w, int h, const std::vector<uint8_t> &rgb)
{
    SnapImage im;
    im.name = name;
    im.w = w;
    im.h = h;
    im.rgb.resize((size_t)w * h * 3);
    if (rgb.size() < im.rgb.size())
        return SnapImage();
    for (int y = 0; y < h; y++)
        memcpy(&im.rgb[(size_t)y * w * 3], &rgb[(size_t)(h - 1 - y) * w * 3], (size_t)w * 3);
    return im;
}

/** An 8-bit frame with its palette (0..255 per component) as a picture. */
static SnapImage snap_from_indexed(const char *name, int w, int h, const std::vector<uint8_t> &px,
                                   const uint8_t *pal)
{
    SnapImage im;
    im.name = name;
    im.w = w;
    im.h = h;
    im.rgb.resize((size_t)w * h * 3);
    for (size_t i = 0; i < (size_t)w * h && i < px.size(); i++)
        memcpy(&im.rgb[i * 3], &pal[3 * px[i]], 3);
    return im;
}

static bool snap_write_png(const std::string &path, const SnapImage &im)
{
    if (im.w <= 0 || im.h <= 0)
        return false;
    FILE *f = fopen(path.c_str(), "wb");
    if (!f)
        return false;
    png_structp png = png_create_write_struct(PNG_LIBPNG_VER_STRING, nullptr, nullptr, nullptr);
    png_infop info = png ? png_create_info_struct(png) : nullptr;
    if (!png || !info || setjmp(png_jmpbuf(png))) {
        png_destroy_write_struct(&png, &info);
        fclose(f);
        return false;
    }
    png_init_io(png, f);
    png_set_compression_level(png, 6);
    png_set_IHDR(png, info, im.w, im.h, 8, PNG_COLOR_TYPE_RGB, PNG_INTERLACE_NONE, PNG_COMPRESSION_TYPE_DEFAULT,
                 PNG_FILTER_TYPE_DEFAULT);
    png_write_info(png, info);
    for (int y = 0; y < im.h; y++)
        png_write_row(png, (png_const_bytep)&im.rgb[(size_t)y * im.w * 3]);
    png_write_end(png, nullptr);
    png_destroy_write_struct(&png, &info);
    fclose(f);
    return true;
}

/** s with the home folder written "~" (both slash kinds). */
static std::string snap_redact(std::string s)
{
    const char *home = getenv("USERPROFILE");
    if (!home || !*home)
        home = getenv("HOME");
    if (!home || strlen(home) < 3)
        return s;
    std::string h = home;
    std::string variants[3] = {h, h, h};
    std::replace(variants[1].begin(), variants[1].end(), '\\', '/');
    std::replace(variants[2].begin(), variants[2].end(), '/', '\\');
    for (const std::string &v : variants) {
        size_t p = 0;
        while ((p = s.find(v, p)) != std::string::npos) {
            s.replace(p, v.size(), "~");
            p += 1;
        }
    }
    return s;
}

/** A JSON string literal. */
static std::string snap_json_str(const std::string &s)
{
    std::string o = "\"";
    for (unsigned char c : s) {
        if (c == '"' || c == '\\') {
            o += '\\';
            o += (char)c;
        } else if (c == '\n') {
            o += "\\n";
        } else if (c < 0x20) {
            char b[8];
            snprintf(b, sizeof(b), "\\u%04x", c);
            o += b;
        } else {
            o += (char)c;
        }
    }
    return o + "\"";
}

/** What state.json says besides the world. */
struct SnapInfo {
    std::string program;          // syndwars-hd, syndwars-vr
    std::string trigger;          // key, controller
    std::string command_line;
    std::string launcher_version;
    std::string desktop_look, headset_look;
    std::string xr_runtime, xr_system;
    bool fog = false;
    double frame_ms_avg = 0, frame_ms_max = 0;
};

/** state.json: versions, system, options and the game's state. */
static std::string snap_state_json(const SnapInfo &in, const WorldSnapshot &snap)
{
    std::string j = "{\n";
    char b[512];
    auto field = [&](const char *k, const std::string &v, bool last = false) {
        j += std::string("  \"") + k + "\": " + v + (last ? "\n" : ",\n");
    };
    time_t now = time(nullptr);
    char ts[64];
    strftime(ts, sizeof(ts), "%Y-%m-%dT%H:%M:%S", localtime(&now));
    field("format", "1");
    field("time", snap_json_str(ts));
    field("program", snap_json_str(in.program));
    field("version", snap_json_str(SWARS_VERSION));
    field("launcher_version", snap_json_str(in.launcher_version));
    field("trigger", snap_json_str(in.trigger));
    SDL_version sv;
    SDL_GetVersion(&sv);
    snprintf(b, sizeof(b), "%s, SDL %d.%d.%d, %d CPUs, %d MB RAM", SDL_GetPlatform(), sv.major, sv.minor, sv.patch,
             SDL_GetCPUCount(), SDL_GetSystemRAM());
    field("os", snap_json_str(b));
    auto gl = [](GLenum e) {
        const GLubyte *s = glGetString(e);
        return std::string(s ? (const char *)s : "");
    };
    field("gpu", snap_json_str(gl(GL_RENDERER)));
    field("gpu_vendor", snap_json_str(gl(GL_VENDOR)));
    field("gl_version", snap_json_str(gl(GL_VERSION)));
    field("xr_runtime", snap_json_str(in.xr_runtime));
    field("xr_system", snap_json_str(in.xr_system));
    field("command_line", snap_json_str(snap_redact(in.command_line)));
    field("desktop_look", snap_json_str(in.desktop_look));
    field("headset_look", snap_json_str(in.headset_look));
    field("fog", in.fog ? "true" : "false");
    snprintf(b, sizeof(b), "{\"avg\": %.2f, \"max\": %.2f}", in.frame_ms_avg, in.frame_ms_max);
    field("frame_ms", b);
    const SwvHeader &h = snap.hdr;
    field("world_valid", snap.valid ? "true" : "false");
    field("in_mission", h.in_mission ? "true" : "false");
    snprintf(b, sizeof(b), "%u", h.gameturn);
    field("game_turn", b);
    snprintf(b, sizeof(b), "%u", h.map_no);
    field("map", b);
    snprintf(b, sizeof(b), "%u", snap.hud_info.mission_status);
    field("mission_status", b);
    field("objective", snap_json_str(snap.hud_info.objective));
    snprintf(b, sizeof(b), "{\"x\": %.1f, \"y\": %.1f, \"z\": %.1f, \"angle\": %.3f, \"scale\": %u, \"tilt\": %d, "
                           "\"perspective\": %u}",
             h.cam_x, h.cam_y, h.cam_z, h.cam_angle, h.view_scale, h.view_tilt, h.view_perspective);
    field("camera", b);
    snprintf(b, sizeof(b), "%u", h.selected);
    field("selected", b);
    snprintf(b, sizeof(b), "%u", h.n_things);
    field("things", b);
    // the player's agents
    std::string ag = "[";
    for (int i = 0; i < SWV_AGENTS_MAX; i++) {
        const SwvHudAgent &a = snap.hud_info.agents[i];
        if (a.thing == 0)
            continue;
        const SwvThing *th = nullptr;
        for (const SwvThing &t : snap.things)
            if (t.index == a.thing) {
                th = &t;
                break;
            }
        snprintf(b, sizeof(b),
                 "%s\n    {\"thing\": %u, \"flags\": %u, \"weapon\": %u, \"weapons\": %u, \"health\": %d, "
                 "\"max_health\": %d, \"energy\": %d, \"shield\": %d, \"target\": %u, \"x\": %.1f, \"y\": %.1f, "
                 "\"z\": %.1f}",
                 ag.size() > 1 ? "," : "", a.thing, a.flags, a.current_weapon, a.weapons, a.health, a.max_health,
                 a.energy, a.shield, a.target, th ? th->x : 0.0f, th ? th->y : 0.0f, th ? th->z : 0.0f);
        ag += b;
    }
    ag += ag.size() > 1 ? "\n  ]" : "]";
    field("agents", ag, true);
    j += "}\n";
    return j;
}

/** Writes the snapshots, each on a worker thread. */
class SnapshotWriter {
public:
    struct Job {
        std::vector<SnapImage> images;
        std::vector<std::pair<std::string, std::string>> texts;  // name, content
        std::vector<std::pair<std::string, std::string>> copies; // source path, name
        std::vector<std::pair<std::string, std::vector<uint8_t>>> blobs;
    };

    ~SnapshotWriter()
    {
        for (std::thread &t : workers_)
            if (t.joinable())
                t.join();
    }

    void set_dir(const std::string &d) { dir_ = d; }

    /** The snapshots' folder, made absolute (the game changes folder). */
    std::string dir()
    {
        if (dir_.empty()) {
            char *p = SDL_GetPrefPath("SyndWarsFX", "snapshots");
            dir_ = p ? p : "snapshots";
            SDL_free(p);
        }
        std::error_code ec;
        std::filesystem::path abs = std::filesystem::absolute(dir_, ec);
        if (!ec)
            dir_ = abs.string();
        return dir_;
    }

    /** Starts writing job into a new folder; returns its path. */
    std::string save(Job job)
    {
        namespace fs = std::filesystem;
        time_t now = time(nullptr);
        char name[64];
        strftime(name, sizeof(name), "%Y-%m-%d_%H-%M-%S", localtime(&now));
        fs::path base = fs::path(dir()) / name;
        fs::path final_dir = base;
        std::error_code ec;
        for (int n = 2; fs::exists(final_dir, ec) || fs::exists(final_dir.string() + ".tmp", ec); n++)
            final_dir = base.string() + "_" + std::to_string(n);
        std::string folder = final_dir.string();
        busy_++;
        workers_.emplace_back([this, folder, job = std::move(job)]() {
            write(folder, job);
            busy_--;
        });
        return folder;
    }

    bool busy() const { return busy_.load() > 0; }

private:
    static void write(const std::string &folder, const Job &job)
    {
        namespace fs = std::filesystem;
        std::string tmp = folder + ".tmp";
        std::error_code ec;
        fs::create_directories(tmp, ec);
        if (ec) {
            logf("snapshot: cannot make %s: %s", snap_redact(tmp).c_str(), ec.message().c_str());
            return;
        }
        for (const SnapImage &im : job.images)
            if (!snap_write_png((fs::path(tmp) / (im.name + ".png")).string(), im))
                logf("snapshot: %s.png not written", im.name.c_str());
        for (const auto &t : job.texts) {
            FILE *f = fopen((fs::path(tmp) / t.first).string().c_str(), "wb");
            if (f) {
                fwrite(t.second.data(), 1, t.second.size(), f);
                fclose(f);
            }
        }
        for (const auto &bl : job.blobs) {
            FILE *f = fopen((fs::path(tmp) / bl.first).string().c_str(), "wb");
            if (f) {
                fwrite(bl.second.data(), 1, bl.second.size(), f);
                fclose(f);
            }
        }
        for (const auto &c : job.copies) {
            // the game's log may be long: its last 1 MB
            FILE *in = fopen(c.first.c_str(), "rb");
            if (!in)
                continue;
            fseek(in, 0, SEEK_END);
            long n = ftell(in);
            long from = n > (1 << 20) ? n - (1 << 20) : 0;
            fseek(in, from, SEEK_SET);
            std::string data((size_t)(n - from), '\0');
            size_t got = fread(&data[0], 1, data.size(), in);
            fclose(in);
            data.resize(got);
            data = snap_redact(data);
            FILE *f = fopen((fs::path(tmp) / c.second).string().c_str(), "wb");
            if (f) {
                fwrite(data.data(), 1, data.size(), f);
                fclose(f);
            }
        }
        fs::rename(tmp, folder, ec);
        if (ec)
            logf("snapshot: cannot finish %s: %s", snap_redact(folder).c_str(), ec.message().c_str());
        else
            logf("snapshot saved to %s", snap_redact(folder).c_str());
    }

    std::string dir_;
    std::vector<std::thread> workers_;
    std::atomic<int> busy_{0};
};

/** The frame times, for state.json. */
struct FrameTimes {
    double last = 0, sum = 0, max = 0;
    int n = 0;
    void tick(double t)
    {
        if (last > 0) {
            double ms = (t - last) * 1000.0;
            sum += ms;
            max = std::max(max, ms);
            if (++n >= 600) { // about 10 s
                avg_ = sum / n;
                max_ = max;
                sum = max = 0;
                n = 0;
            }
        }
        last = t;
    }
    double avg() const { return n > 0 && avg_ == 0 ? sum / n : avg_; }
    double peak() const { return max_ > 0 ? max_ : max; }

private:
    double avg_ = 0, max_ = 0;
};

/** The command line as one string. */
static std::string snap_command_line(int argc, char **argv)
{
    std::string s;
    for (int i = 0; i < argc; i++) {
        if (i)
            s += ' ';
        bool q = strchr(argv[i], ' ') != nullptr;
        if (q)
            s += '"';
        s += argv[i];
        if (q)
            s += '"';
    }
    return s;
}
