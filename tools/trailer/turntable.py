"""Renders a character of the HD pack playing one clip, the camera orbiting.

blender -b --factory-startup --python turntable.py -- GLB CLIP WEAPON FRAMES YAW0 YAW1 OUTDIR [W H] [DIST_K]
  WEAPON: none, uzi or minigun. YAW in degrees (0: in front).
"""
import math
import os
import sys

import bpy
from mathutils import Vector

a = sys.argv[sys.argv.index('--') + 1:]
glb, clip, weapon, frames = a[0], a[1], a[2], int(a[3])
yaw0, yaw1, out = float(a[4]), float(a[5]), a[6]
W, H = (int(a[7]), int(a[8])) if len(a) > 8 else (1920, 1080)
dist_k = float(a[9]) if len(a) > 9 else 1.0

bpy.ops.wm.read_factory_settings(use_empty=True)
bpy.ops.import_scene.gltf(filepath=glb)
sc = bpy.context.scene

arm = None
meshes = []
for o in list(bpy.data.objects):
    if o.type == 'ARMATURE':
        arm = o
    elif o.name.startswith('Icosphere'):
        bpy.data.objects.remove(o, do_unlink=True)
    elif o.type == 'MESH':
        if o.name.startswith('weapon_'):
            show = o.name == 'weapon_' + weapon
            o.hide_render = not show
            o.hide_viewport = not show
        else:
            meshes.append(o)

# the clip, looped over the shot
ad = arm.animation_data
for tr in ad.nla_tracks:
    tr.mute = True
ad.action = None
act = bpy.data.actions[clip]
f0, f1 = act.frame_range
track = ad.nla_tracks.new()
strip = track.strips.new(clip, 1, act)
strip.repeat = max(1.0, frames / max(1.0, f1 - f0) + 1)
sc.frame_start, sc.frame_end = 1, frames
sc.render.fps = 30

# size of the character (its rest pose)
sc.frame_set(1)
bpy.context.view_layer.update()
zs, xs, ys = [], [], []
for m in meshes:
    for c in m.bound_box:
        w = m.matrix_world @ Vector(c)
        zs.append(w.z), xs.append(w.x), ys.append(w.y)
height = max(zs) - min(zs)
cx, cy = (max(xs) + min(xs)) / 2, (max(ys) + min(ys)) / 2
target = Vector((cx, cy, min(zs) + height * 0.52))

# stage: a dark floor, fog-blue world
world = bpy.data.worlds.new('w')
sc.world = world
world.use_nodes = True
bg = world.node_tree.nodes['Background']
bg.inputs[0].default_value = (0.012, 0.016, 0.026, 1)
bg.inputs[1].default_value = 1.0
bpy.ops.mesh.primitive_plane_add(size=40, location=(0, 0, min(zs)))
floor = bpy.context.object
mat = bpy.data.materials.new('floor')
mat.use_nodes = True
p = mat.node_tree.nodes['Principled BSDF']
p.inputs['Base Color'].default_value = (0.02, 0.022, 0.03, 1)
p.inputs['Roughness'].default_value = 0.35
floor.data.materials.append(mat)


def light(name, kind, energy, color, loc, size=2.0):
    ld = bpy.data.lights.new(name, kind)
    ld.energy = energy
    ld.color = color
    if kind == 'AREA':
        ld.size = size
    o = bpy.data.objects.new(name, ld)
    sc.collection.objects.link(o)
    o.location = loc
    d = target - Vector(loc)
    o.rotation_euler = d.to_track_quat('-Z', 'Y').to_euler()
    return o


s = height / 1.8
light('key', 'AREA', 500 * s * s, (1.0, 0.82, 0.62), (2.4 * s, -2.6 * s, 2.6 * s), 2.5 * s)
light('rim', 'AREA', 1800 * s * s, (0.3, 0.75, 1.0), (-1.8 * s, 2.6 * s, 2.4 * s), 2.0 * s)
light('fill', 'AREA', 180 * s * s, (0.7, 0.75, 1.0), (-2.8 * s, -2.0 * s, 1.2 * s), 3.0 * s)

# camera orbiting the character
cam_d = bpy.data.cameras.new('cam')
cam_d.lens = 50
cam = bpy.data.objects.new('cam', cam_d)
sc.collection.objects.link(cam)
sc.camera = cam
dist = height * 3.4 * dist_k
for f in range(1, frames + 1):
    t = (f - 1) / max(1, frames - 1)
    t = t * t * (3 - 2 * t)  # ease in and out
    yaw = math.radians(yaw0 + (yaw1 - yaw0) * t)
    loc = target + Vector((math.sin(yaw) * dist, -math.cos(yaw) * dist, height * 0.12))
    cam.location = loc
    cam.rotation_euler = (target - loc).to_track_quat('-Z', 'Y').to_euler()
    cam.keyframe_insert('location', frame=f)
    cam.keyframe_insert('rotation_euler', frame=f)

r = sc.render
for eng in ('BLENDER_EEVEE', 'BLENDER_EEVEE_NEXT'):
    try:
        r.engine = eng
        break
    except TypeError:
        pass
r.resolution_x, r.resolution_y, r.resolution_percentage = W, H, 100
r.image_settings.file_format = 'JPEG'
r.image_settings.quality = 92
sc.view_settings.view_transform = 'AgX'
sc.view_settings.look = 'AgX - Punchy' if 'AgX - Punchy' in [i.identifier for i in sc.view_settings.bl_rna.properties['look'].enum_items] else 'None'
r.filepath = os.path.join(out, 'f')
os.makedirs(out, exist_ok=True)
bpy.ops.render.render(animation=True)
print('RENDERED', out, frames)
