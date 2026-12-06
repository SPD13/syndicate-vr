"""Joins the trailer's frames and music into an MP4 (H.264 + AAC).

blender -b --factory-startup --python encode.py -- FRAMES_DIR MUSIC.wav OUT.mp4
"""
import os
import sys

import bpy

frames_dir, music, out = sys.argv[sys.argv.index('--') + 1:][:3]
names = sorted(f for f in os.listdir(frames_dir) if f.endswith('.jpg'))
sc = bpy.context.scene
r = sc.render
r.resolution_x, r.resolution_y, r.resolution_percentage = 1920, 1080, 100
r.fps, r.fps_base = 30, 1.0
sc.frame_start, sc.frame_end = 1, len(names)
se = sc.sequence_editor_create()
strips = se.strips if hasattr(se, 'strips') else se.sequences
img = strips.new_image(name='frames', filepath=os.path.join(frames_dir, names[0]), channel=1, frame_start=1)
for n in names[1:]:
    img.elements.append(n)
snd = strips.new_sound(name='music', filepath=music, channel=2, frame_start=1)
if hasattr(r.image_settings, 'media_type'):
    r.image_settings.media_type = 'VIDEO'
r.image_settings.file_format = 'FFMPEG'
r.ffmpeg.format = 'MPEG4'
r.ffmpeg.codec = 'H264'
r.ffmpeg.constant_rate_factor = 'HIGH'
r.ffmpeg.ffmpeg_preset = 'GOOD'
r.ffmpeg.gopsize = 30
r.ffmpeg.audio_codec = 'AAC'
r.ffmpeg.audio_bitrate = 192
r.ffmpeg.audio_channels = 'STEREO'
r.ffmpeg.audio_mixrate = 44100
r.use_sequencer = True
r.filepath = out
bpy.ops.render.render(animation=True)
print('ENCODED', out, len(names), 'frames, sound', snd.frame_final_duration)
