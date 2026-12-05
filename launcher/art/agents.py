# Renders Syndicate Wars agents (the rebuilt models) for the launcher's banner.
# blender -b --factory-startup --python agents.py -- OUT.png W H
import bpy, os, sys, math
from mathutils import Vector

argv = sys.argv[sys.argv.index("--") + 1:] if "--" in sys.argv else []
OUT = os.path.abspath(argv[0] if argv else "agents.png")
W = int(argv[1]) if len(argv) > 1 else 1520
H = int(argv[2]) if len(argv) > 2 else 520
# the assets repository next to this one (or $SWARS_ASSETS3D); only read
ASSETS = os.environ.get("SWARS_ASSETS3D") or os.path.join(
    os.path.dirname(os.path.abspath(__file__)), "..", "..", "..", "assets3d")
GLB = os.path.join(ASSETS, "models", "agent", "agent_armed.glb")

bpy.ops.wm.read_factory_settings(use_empty=True)
sc = bpy.context.scene

# (x, y, facing degrees, action, frame, weapon)
AGENTS = [
    (0.15, -1.2, 8, "rifle_idle", 20, "minigun"),
    (-0.85, 0.85, 20, "pistol_idle", 10, "uzi"),
    (0.8, 1.0, -22, "rifle_aim", 25, "minigun"),
    (-1.6, 1.9, 30, "pistol_idle", 22, "uzi"),
]

for i, (x, y, rot, act, frame, weapon) in enumerate(AGENTS):
    before = set(bpy.data.objects)
    bpy.ops.import_scene.gltf(filepath=GLB)
    new = [o for o in bpy.data.objects if o not in before]
    arm = next(o for o in new if o.type == "ARMATURE")
    for o in new:
        n = o.name
        if n.startswith("Icosphere") or n.startswith("lhand_"):
            o.hide_render = True
        if n.startswith("weapon_"):
            o.hide_render = weapon is None or not n.startswith("weapon_" + weapon)
    arm.location = (x, y, 0)
    arm.rotation_mode = "XYZ"
    arm.rotation_euler = (0, 0, math.radians(rot))
    ad = arm.animation_data or arm.animation_data_create()
    a = bpy.data.actions[act] if act in bpy.data.actions else None
    # each import adds its own copy (name.001...); take the newest of that name
    cands = [x for x in bpy.data.actions if x.name == act or x.name.startswith(act + ".")]
    a = sorted(cands, key=lambda x: x.name)[-1]
    ad.action = a
    try:
        if a.slots and ad.action_slot is None:
            ad.action_slot = a.slots[0]
    except AttributeError:
        pass
    # bake the pose of that frame: an object's own frame via an NLA offset
    arm["frame"] = frame
    ad.action_extrapolation = "HOLD"
    ad.action_influence = 1.0
    tr = ad.nla_tracks.new()
    st = tr.strips.new(a.name, 1, a)
    st.action_frame_start = frame
    st.action_frame_end = frame + 1
    st.frame_end = 1000
    ad.action = None

sc.frame_set(1)

# camera: low, looking slightly up at the group
cam_data = bpy.data.cameras.new("cam")
cam_data.lens = 50
cam = bpy.data.objects.new("cam", cam_data)
sc.collection.objects.link(cam)
sc.camera = cam
cam.location = (-0.2, -8.6, 0.7)
target = Vector((-0.4, 1.0, 1.0))
cam_data.shift_x = -0.24
cam_data.shift_y = 0.03
cam.rotation_mode = "QUATERNION"
cam.rotation_quaternion = (target - cam.location).to_track_quat("-Z", "Y")

def light(name, kind, loc, energy, color, size=1.0, aim=(0, 0.8, 1.0)):
    d = bpy.data.lights.new(name, kind)
    d.energy = energy
    d.color = color
    if kind == "AREA":
        d.size = size
    o = bpy.data.objects.new(name, d)
    sc.collection.objects.link(o)
    o.location = loc
    o.rotation_mode = "QUATERNION"
    o.rotation_quaternion = (Vector(aim) - Vector(loc)).to_track_quat("-Z", "Y")
    return o

light("key", "AREA", (-3.5, -4.0, 3.2), 900, (0.62, 0.78, 1.0), 3.0)     # cool front key
light("rim_r", "AREA", (3.5, 4.0, 2.6), 2200, (1.0, 0.16, 0.08), 2.0)    # red rim, back right
light("rim_l", "AREA", (-4.0, 4.5, 2.4), 1500, (0.15, 0.75, 1.0), 2.0)   # cyan rim, back left
light("fill", "AREA", (0.5, -5.0, 0.2), 120, (1.0, 0.9, 0.8), 4.0)

sc.render.engine = "BLENDER_EEVEE"
sc.render.resolution_x = W
sc.render.resolution_y = H
sc.render.film_transparent = True
sc.render.image_settings.file_format = "PNG"
sc.render.image_settings.color_mode = "RGBA"
sc.view_settings.view_transform = "AgX"
sc.view_settings.look = "AgX - Punchy"
world = bpy.data.worlds.new("w")
world.color = (0.01, 0.012, 0.02)
sc.world = world
try:
    sc.eevee.taa_render_samples = 64
except AttributeError:
    pass
sc.render.filepath = OUT
bpy.ops.render.render(write_still=True)
print("WROTE", OUT)
