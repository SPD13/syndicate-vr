// Syndicate Wars VR viewer: records the desktop window as numbered TGA
// frames (--record DIR FPS SECONDS [START]), for videos (a trailer).
//
// The table program records on a fixed clock: each frame is 1/FPS seconds
// of game, however long it takes to draw and save, so the video plays
// smoothly. syndwars-hd's game runs on its own thread at its own pace: its
// frames are taken as they come, with their time in DIR/times.txt, to be
// spread on a regular rate when the video is made.
#pragma once

#include <algorithm>
#include <condition_variable>
#include <cstdio>
#include <deque>
#include <filesystem>
#include <mutex>
#include <string>
#include <thread>
#include <vector>

#include "common.h"

struct Recorder {
    std::string dir;
    double fps = 30, seconds = 0, start = 0;
    bool fixed_clock = false;
    bool on_end = false; // the recording is over (the program quits)

    bool on() const { return !dir.empty(); }

    /** Takes --record DIR FPS SECONDS [START]; returns the arguments used. */
    int parse(int argc, char **argv, int i)
    {
        if (i + 3 >= argc)
            return 0;
        dir = argv[i + 1];
        fps = std::max(1.0, atof(argv[i + 2]));
        seconds = atof(argv[i + 3]);
        int used = 3;
        if (i + 4 < argc && argv[i + 4][0] != '-') {
            start = atof(argv[i + 4]);
            used = 4;
        }
        return used;
    }

    /** The fixed clock's time of the next frame (table program). */
    double next_time() const { return frame_ / fps; }
    void advance() { frame_++; }

    /** Saves the window if T (seconds since the start) is in the recording;
     * returns false once the recording is over (the program then quits). */
    bool frame(double t, int w, int h)
    {
        if (!on() || on_end)
            return true;
        if (t < start)
            return true;
        if (t >= start + seconds) {
            finish();
            return false;
        }
        if (!worker_.joinable()) {
            make_dirs(dir);
            times_ = fopen((dir + "/times.txt").c_str(), "w");
            worker_ = std::thread([this] { run(); });
            logf("recording %s: %.0f fps, %.1f s", dir.c_str(), fps, seconds);
        }
        Job j;
        j.w = w;
        j.h = h;
        j.n = saved_++;
        j.px.resize((size_t)w * h * 3);
        glPixelStorei(GL_PACK_ALIGNMENT, 1);
        glReadPixels(0, 0, w, h, GL_BGR, GL_UNSIGNED_BYTE, j.px.data());
        if (times_)
            fprintf(times_, "%d %.4f\n", j.n, t - start);
        std::unique_lock<std::mutex> lk(mu_);
        // a slow disk: wait rather than fill the memory
        cv_.wait(lk, [&] { return jobs_.size() < 64; });
        jobs_.push_back(std::move(j));
        cv_.notify_all();
        return true;
    }

    void finish()
    {
        if (!worker_.joinable())
            return;
        {
            std::lock_guard<std::mutex> lk(mu_);
            done_ = true;
        }
        cv_.notify_all();
        worker_.join();
        if (times_)
            fclose(times_);
        times_ = nullptr;
        logf("recorded %d frames to %s", saved_, dir.c_str());
    }

    ~Recorder() { finish(); }

private:
    struct Job {
        int w = 0, h = 0, n = 0;
        std::vector<uint8_t> px;
    };
    std::thread worker_;
    std::mutex mu_;
    std::condition_variable cv_;
    std::deque<Job> jobs_;
    bool done_ = false;
    int frame_ = 0, saved_ = 0;
    FILE *times_ = nullptr;

    static void make_dirs(const std::string &d)
    {
        std::error_code ec;
        std::filesystem::create_directories(d, ec);
    }

    void run()
    {
        for (;;) {
            Job j;
            {
                std::unique_lock<std::mutex> lk(mu_);
                cv_.wait(lk, [&] { return done_ || !jobs_.empty(); });
                if (jobs_.empty())
                    return;
                j = std::move(jobs_.front());
                jobs_.pop_front();
            }
            cv_.notify_all();
            char name[64];
            snprintf(name, sizeof(name), "/f%05d.tga", j.n);
            FILE *f = fopen((dir + name).c_str(), "wb");
            if (!f)
                continue;
            // uncompressed true colour, origin bottom left: the rows as
            // glReadPixels gives them
            uint8_t hdr[18] = {0, 0, 2};
            hdr[12] = (uint8_t)(j.w & 255);
            hdr[13] = (uint8_t)(j.w >> 8);
            hdr[14] = (uint8_t)(j.h & 255);
            hdr[15] = (uint8_t)(j.h >> 8);
            hdr[16] = 24;
            fwrite(hdr, 1, sizeof(hdr), f);
            fwrite(j.px.data(), 1, j.px.size(), f);
            fclose(f);
        }
    }
};
