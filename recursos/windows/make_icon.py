"""Dibuja el ícono del Traductor (squircle azul con dos globos «A» y «Ñ»): web/icon.png, app.ico e icon-512.png."""
from PIL import Image, ImageDraw, ImageFilter, ImageFont
import math, os
AQUI = os.path.dirname(os.path.abspath(__file__))          # recursos/windows
RAIZ = os.path.dirname(os.path.dirname(AQUI))               # raíz del código
S = 1024
def squircle_mask(size, n=5.0, pad=0):
    m = Image.new("L", (size, size), 0)
    d = ImageDraw.Draw(m)
    r = size/2 - pad
    pts = []
    for i in range(720):
        t = 2*math.pi*i/720
        c, s = math.cos(t), math.sin(t)
        x = abs(c)**(2/n)*r*(1 if c>=0 else -1)
        y = abs(s)**(2/n)*r*(1 if s>=0 else -1)
        pts.append((size/2+x, size/2+y))
    d.polygon(pts, fill=255)
    return m
# fondo degradado diagonal
bg = Image.new("RGBA", (S, S))
px = bg.load()
c1, c2, c3 = (18, 64, 190), (26, 140, 255), (40, 214, 220)
for y in range(S):
    for x in range(S):
        t = (x*0.45 + y*0.55)/S
        if t < 0.5:
            k = t/0.5; a, b = c1, c2
        else:
            k = (t-0.5)/0.5; a, b = c2, c3
        px[x, y] = tuple(int(a[i]+(b[i]-a[i])*k) for i in range(3)) + (255,)
# brillo suave arriba a la izquierda
glow = Image.new("RGBA", (S, S), (0,0,0,0))
gd = ImageDraw.Draw(glow)
gd.ellipse((-200, -380, 900, 420), fill=(255,255,255,70))
glow = glow.filter(ImageFilter.GaussianBlur(120))
bg = Image.alpha_composite(bg, glow)

def bubble(box, tail, fill, blur_shadow=True):
    layer = Image.new("RGBA", (S, S), (0,0,0,0))
    d = ImageDraw.Draw(layer)
    d.rounded_rectangle(box, radius=110, fill=fill)
    d.polygon(tail, fill=fill)
    return layer

font_path = "/usr/share/fonts/truetype/dejavu/DejaVuSans-Bold.ttf"
# burbuja trasera (A)
back_box = (150, 190, 600, 560)
back = bubble(back_box, [(230, 540), (210, 650), (330, 552)], (255,255,255,95))
sh = bubble(back_box, [(230, 540), (210, 650), (330, 552)], (0,20,80,90)).filter(ImageFilter.GaussianBlur(30))
img = Image.alpha_composite(bg, sh.transform((S,S), Image.AFFINE, (1,0,-10,0,1,-24)))
img = Image.alpha_composite(img, back)
d = ImageDraw.Draw(img)
fA = ImageFont.truetype(font_path, 250)
d.text((375, 372), "A", font=fA, fill=(255,255,255,235), anchor="mm")
# burbuja delantera (Ñ)
front_box = (430, 430, 880, 800)
tail = [(790, 780), (820, 900), (690, 792)]
sh2 = bubble(front_box, tail, (0,20,80,120)).filter(ImageFilter.GaussianBlur(36))
img = Image.alpha_composite(img, sh2.transform((S,S), Image.AFFINE, (1,0,0,0,1,-30)))
front = bubble(front_box, tail, (255,255,255,238))
img = Image.alpha_composite(img, front)
# borde de luz en la burbuja delantera
rim = Image.new("RGBA", (S, S), (0,0,0,0))
rd = ImageDraw.Draw(rim)
rd.rounded_rectangle(front_box, radius=110, outline=(255,255,255,255), width=6)
img = Image.alpha_composite(img, rim)
d = ImageDraw.Draw(img)
fN = ImageFont.truetype(font_path, 250)
d.text((655, 610), "Ñ", font=fN, fill=(20, 98, 230, 255), anchor="mm")
# recorte squircle + borde interior sutil
mask = squircle_mask(S, n=5.0, pad=8)
out = Image.new("RGBA", (S, S), (0,0,0,0))
out.paste(img, (0,0), mask)
edge = Image.new("RGBA", (S, S), (0,0,0,0))
inner = squircle_mask(S, n=5.0, pad=14)
ring = Image.eval(mask, lambda v: v)  # placeholder
ed = Image.new("L", (S,S), 0)
ed.paste(mask, (0,0))
ed = Image.composite(Image.new("L",(S,S),0), ed, inner)
edge.putalpha(ed.point(lambda v: int(v*0.35)))
edge_rgb = Image.new("RGBA", (S,S), (255,255,255,0))
edge_rgb.putalpha(ed.point(lambda v: int(v*0.35)))
out = Image.alpha_composite(out, edge_rgb)
big = out.resize((256, 256), Image.LANCZOS)
big.save(os.path.join(RAIZ, "web", "icon.png"), optimize=True)
sizes = [(16,16),(20,20),(24,24),(32,32),(40,40),(48,48),(64,64),(96,96),(128,128),(256,256)]
out.resize((256,256), Image.LANCZOS).save(os.path.join(AQUI, "app.ico"), sizes=sizes)
out.resize((512,512), Image.LANCZOS).save(os.path.join(AQUI, "icon-512.png"))
print("ok")
