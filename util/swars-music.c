/* swars-music: the music of Syndicate Wars from the CD's audio tracks, as
 * the OGG files the game plays (music/track_1.ogg .. track_3.ogg).
 *
 *   swars-music --gog game.gog --out DIR
 *       GOG's CD image; its cue sheet next to it (game.ins, or a .cue)
 *       gives the tracks, else the positions the original installer
 *       (util/syndwarsfx-setup.nsi) used
 *   swars-music --cue IMAGE.cue --out DIR
 *       a CD image (.bin) with its cue sheet
 *
 * The image's audio tracks, in order, become track_1.ogg, track_2.ogg and
 * track_3.ogg (CD audio: 44.1 kHz, 16-bit, stereo). The launcher runs it
 * at install (launcher/install.go). Links with libvorbisenc.
 */
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <time.h>
#include <vorbis/vorbisenc.h>

#ifdef _WIN32
#include <direct.h>
#define mkdir_p(d) _mkdir(d)
#define fseek64 _fseeki64
#define ftell64 _ftelli64
#else
#include <sys/stat.h>
#define mkdir_p(d) mkdir(d, 0755)
#define fseek64 fseeko
#define ftell64 ftello
#endif

#define SECTOR 2352
#define MAX_TRACKS 99
#define TRACKS_WANTED 3

struct Track {
    int number;
    int audio;
    int64_t start, end; /* bytes in the image */
};

static int64_t file_size(const char *path)
{
    FILE *f = fopen(path, "rb");
    int64_t n;
    if (!f)
        return -1;
    fseek64(f, 0, SEEK_END);
    n = ftell64(f);
    fclose(f);
    return n;
}

static void dir_of(const char *path, char *out, size_t n)
{
    const char *s1 = strrchr(path, '/'), *s2 = strrchr(path, '\\');
    const char *s = s1 > s2 ? s1 : s2;
    if (!s) {
        snprintf(out, n, ".");
        return;
    }
    snprintf(out, n, "%.*s", (int)(s - path), path);
}

/* Reads a cue sheet: the image's name (in image) and its tracks; the
 * number of tracks, 0 if it can't be read. */
static int read_cue(const char *cue, char *image, size_t image_n, struct Track *t)
{
    FILE *f = fopen(cue, "r");
    char line[512], dir[1024];
    int n = 0;
    if (!f)
        return 0;
    dir_of(cue, dir, sizeof(dir));
    image[0] = '\0';
    while (fgets(line, sizeof(line), f)) {
        char *p = line;
        while (*p == ' ' || *p == '\t')
            p++;
        if (strncmp(p, "FILE", 4) == 0) {
            char *q1 = strchr(p, '"'), *q2 = q1 ? strchr(q1 + 1, '"') : NULL;
            if (q1 && q2)
                snprintf(image, image_n, "%s/%.*s", dir, (int)(q2 - q1 - 1), q1 + 1);
        } else if (strncmp(p, "TRACK", 5) == 0 && n < MAX_TRACKS) {
            t[n].number = atoi(p + 5);
            t[n].audio = strstr(p, "AUDIO") != NULL;
            t[n].start = t[n].end = -1;
            n++;
        } else if (strncmp(p, "INDEX", 5) == 0 && n > 0) {
            int idx, mm, ss, ff;
            if (sscanf(p + 5, "%d %d:%d:%d", &idx, &mm, &ss, &ff) == 4 && idx == 1)
                t[n - 1].start = ((int64_t)(mm * 60 + ss) * 75 + ff) * SECTOR;
        }
    }
    fclose(f);
    return image[0] ? n : 0;
}

/* Encodes bytes [start, end) of the image (16-bit stereo PCM) into out. */
static int encode(FILE *in, int64_t start, int64_t end, const char *out, const char *label)
{
    vorbis_info vi;
    vorbis_comment vc;
    vorbis_dsp_state vd;
    vorbis_block vb;
    ogg_stream_state os;
    ogg_page og;
    ogg_packet op, op_comm, op_code;
    char tmp[1100];
    unsigned char buf[4096 * 4];
    int64_t pos = start, total = end - start;
    int last_pct = -1, eos = 0;
    FILE *o;

    snprintf(tmp, sizeof(tmp), "%s.tmp", out);
    o = fopen(tmp, "wb");
    if (!o) {
        fprintf(stderr, "cannot write %s\n", tmp);
        return 1;
    }
    vorbis_info_init(&vi);
    if (vorbis_encode_init_vbr(&vi, 2, 44100, 0.6f) != 0) {
        fprintf(stderr, "vorbis_encode_init_vbr failed\n");
        fclose(o);
        return 1;
    }
    vorbis_comment_init(&vc);
    vorbis_comment_add_tag(&vc, "TITLE", label);
    vorbis_comment_add_tag(&vc, "ENCODER", "swars-music");
    vorbis_analysis_init(&vd, &vi);
    vorbis_block_init(&vd, &vb);
    srand((unsigned)time(NULL));
    ogg_stream_init(&os, rand());
    vorbis_analysis_headerout(&vd, &vc, &op, &op_comm, &op_code);
    ogg_stream_packetin(&os, &op);
    ogg_stream_packetin(&os, &op_comm);
    ogg_stream_packetin(&os, &op_code);
    while (ogg_stream_flush(&os, &og)) {
        fwrite(og.header, 1, og.header_len, o);
        fwrite(og.body, 1, og.body_len, o);
    }

    fseek64(in, start, SEEK_SET);
    while (!eos) {
        size_t want = sizeof(buf);
        size_t got;
        if ((int64_t)want > end - pos)
            want = (size_t)(end - pos);
        got = want ? fread(buf, 1, want, in) : 0;
        pos += got;
        if (got < 4) {
            vorbis_analysis_wrote(&vd, 0); /* the end */
        } else {
            long frames = (long)(got / 4), i;
            float **pcm = vorbis_analysis_buffer(&vd, (int)frames);
            for (i = 0; i < frames; i++) {
                pcm[0][i] = (int16_t)(buf[i * 4 + 0] | (buf[i * 4 + 1] << 8)) / 32768.f;
                pcm[1][i] = (int16_t)(buf[i * 4 + 2] | (buf[i * 4 + 3] << 8)) / 32768.f;
            }
            vorbis_analysis_wrote(&vd, (int)frames);
        }
        while (vorbis_analysis_blockout(&vd, &vb) == 1) {
            vorbis_analysis(&vb, NULL);
            vorbis_bitrate_addblock(&vb);
            while (vorbis_bitrate_flushpacket(&vd, &op)) {
                ogg_stream_packetin(&os, &op);
                while (!eos && ogg_stream_pageout(&os, &og)) {
                    fwrite(og.header, 1, og.header_len, o);
                    fwrite(og.body, 1, og.body_len, o);
                    if (ogg_page_eos(&og))
                        eos = 1;
                }
            }
        }
        if (total > 0) {
            int pct = (int)((pos - start) * 100 / total);
            if (pct / 10 != last_pct / 10) {
                printf("%s: %d%%\n", label, pct);
                fflush(stdout);
                last_pct = pct;
            }
        }
    }
    ogg_stream_clear(&os);
    vorbis_block_clear(&vb);
    vorbis_dsp_clear(&vd);
    vorbis_comment_clear(&vc);
    vorbis_info_clear(&vi);
    if (fclose(o) != 0) {
        fprintf(stderr, "cannot write %s\n", tmp);
        return 1;
    }
    remove(out);
    if (rename(tmp, out) != 0) {
        fprintf(stderr, "cannot rename %s\n", tmp);
        return 1;
    }
    return 0;
}

int main(int argc, char **argv)
{
    const char *gog = NULL, *cue = NULL, *out = NULL;
    char image[1024], cue_found[1100], dir[1024];
    struct Track t[MAX_TRACKS];
    int n = 0, i, done = 0;
    int64_t size;
    FILE *in;

    for (i = 1; i < argc; i++) {
        if (!strcmp(argv[i], "--gog") && i + 1 < argc)
            gog = argv[++i];
        else if (!strcmp(argv[i], "--cue") && i + 1 < argc)
            cue = argv[++i];
        else if (!strcmp(argv[i], "--out") && i + 1 < argc)
            out = argv[++i];
    }
    if ((!gog && !cue) || !out) {
        fprintf(stderr, "usage: swars-music --gog game.gog --out DIR\n"
                        "       swars-music --cue IMAGE.cue --out DIR\n");
        return 2;
    }
    if (gog) {
        /* its cue sheet: game.ins (GOG), or game.cue */
        static const char *names[] = {"game.ins", "GAME.INS", "game.cue", "GAME.CUE"};
        dir_of(gog, dir, sizeof(dir));
        for (i = 0; i < 4 && n == 0; i++) {
            snprintf(cue_found, sizeof(cue_found), "%s/%s", dir, names[i]);
            n = read_cue(cue_found, image, sizeof(image), t);
        }
        snprintf(image, sizeof(image), "%s", gog);
        if (n == 0) {
            /* the positions the original installer used */
            static const int64_t pos[4] = {456262128, 556118288, 661238576, 768718320};
            for (i = 0; i < 3; i++) {
                t[i + 1].number = i + 2;
                t[i + 1].audio = 1;
                t[i + 1].start = pos[i];
                t[i + 1].end = pos[i + 1];
            }
            t[0].number = 1;
            t[0].audio = 0;
            t[0].start = 0;
            n = 4;
        }
    } else {
        n = read_cue(cue, image, sizeof(image), t);
        if (n == 0) {
            fprintf(stderr, "cannot read the cue sheet %s\n", cue);
            return 1;
        }
    }
    size = file_size(image);
    if (size <= 0) {
        fprintf(stderr, "cannot read the CD image %s\n", image);
        return 1;
    }
    for (i = 0; i < n; i++) {
        if (t[i].end < 0 || t[i].end > size)
            t[i].end = i + 1 < n && t[i + 1].start > 0 ? t[i + 1].start : size;
        if (t[i].end > size)
            t[i].end = size;
    }
    in = fopen(image, "rb");
    if (!in) {
        fprintf(stderr, "cannot open %s\n", image);
        return 1;
    }
    mkdir_p(out);
    for (i = 0; i < n && done < TRACKS_WANTED; i++) {
        char path[1100], label[32];
        if (!t[i].audio || t[i].start < 0 || t[i].end - t[i].start < SECTOR * 75)
            continue;
        done++;
        snprintf(path, sizeof(path), "%s/track_%d.ogg", out, done);
        snprintf(label, sizeof(label), "track_%d", done);
        printf("%s: CD track %d, %.1f MB of audio\n", label, t[i].number, (t[i].end - t[i].start) / 1e6);
        if (encode(in, t[i].start, t[i].end, path, label) != 0) {
            fclose(in);
            return 1;
        }
    }
    fclose(in);
    if (done == 0) {
        fprintf(stderr, "no audio tracks in %s\n", image);
        return 1;
    }
    printf("%d music tracks written to %s\n", done, out);
    return 0;
}
