const clamp = (v, a, b) => Math.min(b, Math.max(a, v));
const hexRgb = h => { h = h.replace('#', ''); return [parseInt(h.slice(0, 2), 16), parseInt(h.slice(2, 4), 16), parseInt(h.slice(4, 6), 16)]; };
const rgbHex = (r, g, b) => '#' + [r, g, b].map(v => clamp(Math.round(v), 0, 255).toString(16).padStart(2, '0')).join('');
const memo = new Map();
function mixc(a, b, t) {
  const k = a + b + t; let v = memo.get(k);
  if (v) return v;
  const A = hexRgb(a), B = hexRgb(b);
  v = rgbHex(A[0] + (B[0] - A[0]) * t, A[1] + (B[1] - A[1]) * t, A[2] + (B[2] - A[2]) * t);
  memo.set(k, v); return v;
}
const lighten = (c, t) => mixc(c, '#ffffff', t);
const darken = (c, t) => mixc(c, '#000000', t);
const LOOK = {
  styles: [
    ['slick', 'Slicked back', 'Short'], ['part', 'Side part', 'Short'], ['messy', 'Messy', 'Short'], ['spiky', 'Spiky', 'Short'], ['buzz', 'Buzz cut', 'Short'],
    ['bald', 'Bald', 'Short'], ['balding', 'Receding', 'Short'], ['quiff', 'Quiff', 'Short'], ['fringe', 'Fringe', 'Short'], ['curtains', 'Curtains', 'Short'],
    ['curly', 'Curly', 'Short'], ['bowl', 'Bowl cut', 'Short'], ['afro', 'Afro', 'Short'], ['flattop', 'Flat top', 'Short'], ['undercut', 'Undercut', 'Short'], ['pixie', 'Pixie', 'Short'], ['shaggy', 'Shaggy', 'Short'],
    ['bob', 'Bob', 'Medium'], ['bobpart', 'Bob, middle part', 'Medium'], ['mullet', 'Mullet', 'Medium'], ['emo', 'Emo fringe', 'Medium'], ['sidebangs', 'Side bangs', 'Medium'], ['shoulder', 'Shoulder length', 'Medium'],
    ['long', 'Long', 'Long'], ['wavy', 'Long, wavy', 'Long'], ['waist', 'Very long', 'Long'], ['emolong', 'Long emo fringe', 'Long'], ['ponytail', 'Ponytail', 'Long'], ['pigtails', 'Pigtails', 'Long'], ['braid', 'Braid', 'Long'], ['dreads', 'Dreadlocks', 'Long'], ['sidepony', 'Side ponytail', 'Long'],
    ['bun', 'Bun', 'Up'], ['spacebuns', 'Space buns', 'Up'], ['topknot', 'Top knot', 'Up'], ['mohawk', 'Mohawk', 'Up'],
    ['beanie', 'Beanie', 'Hats'], ['cap', 'Cap', 'Hats'], ['hood', 'Hood', 'Hats'], ['bandana', 'Bandana', 'Hats']
  ],
  skins: ['#fbe3d0', '#f6d6bd', '#f0cdb0', '#e9c9a3', '#e2b494', '#d9b08c', '#d9a074', '#c8996e', '#c58b61', '#b98560', '#a8744f', '#8a5a3c', '#7a4b32', '#5a3626', '#f3dcc8', '#eec9a6', '#e5b99a', '#d4a37e', '#b27a55', '#9a6844', '#6b4129', '#4a2e20', '#9fd8a8', '#8ec5e8', '#b9a3e8', '#f0a8c0', '#e07a5f', '#9aa0ad', '#f8e8da', '#c07a50', '#6a4a3a', '#e8d98a'],
  hairs: ['#0f1118', '#161824', '#2a1810', '#3a2a22', '#4a3426', '#5a3a2a', '#6b4a2f', '#7a6350', '#8a6a45', '#8a5a2b', '#8a4f35', '#a8442b', '#c26a3a', '#d98a5c', '#c8b04a', '#e6d089', '#d9d2b0', '#e8e8ee', '#b9bdc8', '#b4ab9c', '#9aa0ad', '#5b5f6b', '#8b3a3a', '#5a2f8a', '#2f5d9a', '#2f8a7a', '#3d8a3a', '#d94f8a', '#5fa3d6', '#c3e1f2', '#f6ae8c', '#1f1230'],
  shirts: ['#4fb0a6', '#d9763c', '#4b5a86', '#8fb4d9', '#c78fd6', '#6aa84f', '#e07a5f', '#1d1f2b', '#eef1f8', '#8a8f9c', '#c8574a', '#e0b84a', '#7c5cbf', '#2f5d50', '#8b3a3a', '#d94f8a', '#5b8ad6', '#b08a3e', '#e5dcc6', '#3d5a8a', '#6a5880', '#4e3a7a', '#7ac943', '#a9b4e6', '#2f5f9a', '#1f6b4a', '#4a4a4e', '#9b958c', '#6fbbe3', '#cde4f1', '#f6ae8c', '#ff8fa3'],
  pants: ['#2d3552', '#1d1f2b', '#3a3f4d', '#5a5f6b', '#4c4d46', '#6b5a45', '#8a7a5a', '#b89a80', '#c9c0b0', '#3d5a8a', '#2b4a6a', '#2f4a3a', '#6a2f3a', '#5a1a28', '#e8e8ee', '#1c2a4a', '#27304a', '#4a5568', '#6b7280', '#9ca3af', '#d1d5db', '#7a5a3c', '#a07850', '#556b4a', '#3a4a2f', '#8a2f3a', '#c8574a', '#e0b84a', '#0f172a', '#7c5cbf', '#4fb0a6', '#d94f8a'],
  shoes: ['#141829', '#2b2b36', '#6b4a2f', '#e8e8ee', '#c8574a', '#3d6a9a', '#0a0a12', '#3a3f4d', '#5a5f6b', '#9aa0ad', '#f4f6fa', '#8a5a3c', '#a8744f', '#c9a27a', '#e0b84a', '#d9763c', '#b8323a', '#d94f8a', '#7c5cbf', '#4fb0a6', '#6aa84f', '#2f5f9a', '#6fbbe3', '#f6ae8c', '#1b1b2f', '#fafafa', '#ffb703', '#fb8500', '#8ecae6', '#023047', '#bc6c25', '#9d4edd'],
  unders: ['#eef1f8', '#f4f6fa', '#e5dcc6', '#b4bccb', '#9a94b8', '#c8424a', '#d9a8a0', '#e0b84a', '#1d1f2b', '#3d5a8a', '#4fb0a6', '#2f5d50', '#6fbbe3', '#cde4f1', '#f6ae8c', '#d94f8a', '#7c5cbf', '#d9763c', '#6aa84f', '#8a8f9c', '#5b5f6b', '#2b2f45', '#a9b4e6', '#c78fd6', '#7ac943', '#f6d6a0', '#8fb4d9', '#b8323a', '#e07a5f', '#f0a8c0', '#9fd8a8', '#8ec5e8'],
  accents: ['#b8323a', '#c8574a', '#e0b84a', '#d9763c', '#4fb0a6', '#2f5f9a', '#1f2a4a', '#4e3a7a', '#6f6f3a', '#9aa07a', '#eef1f8', '#1c2030', '#6fbbe3', '#cde4f1', '#f6ae8c', '#e07a5f', '#d94f8a', '#7c5cbf', '#6aa84f', '#2f5d50', '#8b3a3a', '#3d5a8a', '#b08a3e', '#8a8f9c', '#f4f6fa', '#a9b4e6', '#c78fd6', '#7ac943', '#ffd166', '#06d6a0', '#118ab2', '#ef476f'],
  frames: ['#2b2f45', '#161824', '#6b4a2f', '#b9893a', '#c9ced9', '#d8dee8', '#c8574a', '#cde4f1', '#6fbbe3', '#0a0a12', '#3a3f4d', '#8a8f9c', '#f4f6fa', '#d9763c', '#e0b84a', '#6aa84f', '#2f5f9a', '#4e3a7a', '#d94f8a', '#b8323a', '#4fb0a6', '#7c5cbf', '#a8744f', '#2f5d50', '#ffb703', '#fb8500', '#8ecae6', '#023047', '#bc6c25', '#606c38', '#9d4edd', '#ef476f'],
  patterns: [['none', 'Plain'], ['stripes', 'Stripes'], ['pinstripe', 'Pinstripe'], ['plaid', 'Plaid'], ['checks', 'Checks']],
  outfits: [['tee', 'T-shirt'], ['hoodie', 'Hoodie'], ['ziphoodie', 'Zip hoodie, open'], ['blazer', 'Blazer'], ['cardigan', 'Cardigan'], ['flannel', 'Open overshirt'], ['vest', 'Vest over a shirt'], ['bomber', 'Bomber jacket'], ['turtleneck', 'Turtleneck'], ['shirt', 'Button-up shirt'], ['polo', 'Polo'], ['vneck', 'V-neck top'], ['sweater', 'Sweater'], ['labcoat', 'Lab coat'], ['trackjacket', 'Track jacket, zipped'], ['apron', 'Apron'], ['overalls', 'Overalls'], ['tank', 'Tank top']],
  underOutfits: ['blazer', 'cardigan', 'flannel', 'ziphoodie', 'vest', 'vneck', 'polo', 'sweater', 'trackjacket'],
  bottoms: [['pants', 'Trousers'], ['shorts', 'Shorts'], ['skirt', 'Skirt'], ['miniskirt', 'Mini skirt']],
  glasses: [['glasses', 'Glasses'], ['round', 'Round glasses'], ['shades', 'Sunglasses'], ['monocle', 'Monocle'], ['3d', '3D glasses'], ['vr', 'VR visor']],
  faces: [['stubble', 'Stubble'], ['mustache', 'Moustache'], ['goatee', 'Goatee'], ['beard', 'Beard'], ['longbeard', 'Long beard'], ['sideburns', 'Sideburns'], ['mask', 'Face mask'], ['bandaid', 'Plaster'], ['blush', 'Blush'], ['eyepatch', 'Eye patch'], ['fawkes', 'Guy Fawkes mask']],
  extras: [['headset', 'Headset'], ['mic', 'Headset mic'], ['headphones', 'Headphones'], ['headband', 'Headband'], ['earrings', 'Earrings'], ['tie', 'Tie'], ['bowtie', 'Bow tie'], ['scarf', 'Scarf'], ['badge', 'Badge on a lanyard'], ['necklace', 'Necklace'], ['watch', 'Watch'], ['print', 'Chest print'], ['emblem', 'Chest emblem'], ['backpack', 'Backpack'], ['brows', 'Strong brows'], ['freckles', 'Freckles'], ['cape', 'Cape'], ['scoutcape', 'Scout cloak'], ['wings', 'Wings'], ['tail', 'Cat tail'], ['pin', 'Star pin']],
  fun: [['catears', 'Cat ears'], ['bunnyears', 'Bunny ears'], ['horns', 'Little horns'], ['halo', 'Halo'], ['crown', 'Crown'], ['antenna', 'Antenna'], ['partyhat', 'Party hat'], ['tophat', 'Top hat'], ['hairbow', 'Hair bow'], ['flower', 'Flower'], ['girhood', 'GIR hood'], ['pikachuhood', 'Pikachu hood'], ['strawhat', 'Straw hat'],],
  splits: [['fb', 'Front and back', 'Top and bottom'], ['lr', 'Left and right', 'Left and right'], ['ms', 'Middle and sides', 'Middle and sides'], ['mixed', 'Mixed', 'Mixed']],
  accDefaults: { glasses: '#2b2f45', round: '#b9893a', shades: '#161824', monocle: '#e0b84a', '3d': '#eef1f8', vr: '#2a2d3a', mask: '#cde4f1', bandaid: '#f6ae8c', blush: '#f08a9a', eyepatch: '#1c2030', headset: '#222638', headphones: '#2a2d3a', headband: '#c8574a', earrings: '#e0b84a', tie: 'accent', bowtie: 'accent', scarf: 'accent', badge: '#4fb0a6', necklace: '#e0b84a', emblem: 'accent', print: 'accent', backpack: '#5a6275', watch: '#3a4156', cape: '#b8323a', wings: '#eef1f8', tail: 'hair', pin: '#e0b84a', catears: 'hair', bunnyears: 'hair', horns: '#b8323a', halo: '#e0b84a', crown: '#e0b84a', antenna: '#b8323a', partyhat: '#d94f8a', tophat: '#1c2030', hairbow: '#d94f8a', flower: '#f0a8c0', girhood: '#7ad82a', pikachuhood: '#f6d23a', strawhat: '#e0c068', scoutcape: '#4f6b3a', fawkes: '#f4f1ea' },
  genAccs: [[], [], [], ['glasses'], ['round'], ['shades'], ['headset'], ['headphones'], ['tie'], ['scarf'], ['badge'], ['earrings'], ['glasses', 'stubble'], ['beard'], ['goatee'], ['mustache'], ['stubble'], ['brows', 'freckles'], ['bowtie'], ['backpack'], ['round', 'sideburns'], ['headband'], ['watch'], ['necklace']],
  genBottoms: ['pants', 'pants', 'pants', 'shorts', 'skirt'],
  defaults: { pants: '#2d3552', shoes: '#141829', under: '#eef1f8', accent: '#b8323a' }
};
const outfitOf = p => p.outfit || (p.acc.includes('hoodie') ? 'hoodie' : p.acc.includes('blazer') ? 'blazer' : 'tee');
const grid = (wd, dd, hd) => Array.from({ length: hd }, () => Array.from({ length: dd }, () => new Array(wd).fill(null)));
function charVox(p, pose, f) {
  const wd = 8, dd = 7, hd = 19, g = grid(wd, dd, hd);
  const set = (x, y, z, c) => { if (x >= 0 && x < wd && y >= 0 && y < dd && z >= 0 && z < hd) g[z][y][x] = c; };
  const box = (x0, x1, y0, y1, z0, z1, c) => { for (let z = z0; z <= z1; z++) for (let y = y0; y <= y1; y++) for (let x = x0; x <= x1; x++) set(x, y, z, c); };
  const ink = '#1c2030', white = '#eef1f8', gold = '#e0b84a';
  const outfit = outfitOf(p), bottom = p.bottom || 'pants', pants = p.pants || LOOK.defaults.pants, shoe = p.shoes || LOOK.defaults.shoes, beardC = p.beard || p.hair;
  const under = p.under || white, red = p.accent || LOOK.defaults.accent, pattern = p.pattern || 'none';
  const ac = (id, d) => (p.acc_colours && p.acc_colours[id]) || d;
  const sleep = pose === 'sleep', hy = sleep ? 1 : 0, hz = sleep ? -1 : 0, fy = 5 + hy, fp = sleep ? fy : fy + 1, has = a => p.acc.includes(a);
  const hb = (x0, x1, y0, y1, z0, z1, c) => box(x0, x1, y0 + hy, y1 + hy, z0 + hz, z1 + hz, c || p.hair);
  const hs = (x, y, z, c) => set(x, y + hy, z + hz, c || p.hair);
  const jacket = darken(p.shirt, 0.22), coat = '#f4f6fa', canvas = '#b79562';
  const base = outfit === 'vest' ? under : p.shirt;
  const armMark = '#arm', sleeve = { blazer: jacket, vest: under, labcoat: coat, tank: p.skin, trackjacket: armMark }[outfit] || p.shirt;
  const legC = pants;

  const carrying = pose === 'carry0' || pose === 'carry1', walking = carrying || pose === 'walk0' || pose === 'walk1', stride = walking ? (f ? 1 : -1) : 0;
  const leg = (x0, x1, d) => {
    if (bottom === 'pants' || bottom === 'shorts') box(x0, x1, 2, 3, 2, 2, legC);
    const lower = bottom === 'pants' ? legC : p.skin;
    const lift = d < 0 ? 1 : 0;
    box(x0, x1, 2 + d, 3 + d, 1, 1, lower); box(x0, x1, 2 + 2 * d, 3 + 2 * d, lift, lift, lower);
    box(x0, x1, 3 + 2 * d, 4 + 2 * d, lift, lift, shoe);
  };
  leg(2, 3, stride); leg(4, 5, -stride);
  if (bottom !== 'pants' && bottom !== 'shorts' && bottom !== 'miniskirt') box(1, 6, 1, 4, 2, 2, legC);

  box(1, 6, 1, 4, 3, 8, base); box(1, 6, 4, 4, 8, 8, lighten(base, 0.18)); box(3, 4, 2, 3, 9, 9, p.skin);
  if (bottom === 'skirt') box(1, 6, 1, 4, 3, 3, legC);
  if (bottom === 'miniskirt') { box(1, 6, 1, 4, 4, 4, legC); box(0, 7, 0, 5, 3, 3, legC); }

  switch (outfit) {
    case 'hoodie': box(2, 5, 1, 1, 9, 10, p.shirt); box(3, 4, 4, 4, 4, 4, lighten(p.shirt, 0.25)); break;
    case 'ziphoodie':
      box(2, 5, 1, 1, 9, 10, p.shirt); box(3, 4, 4, 4, 3, 8, under); set(3, 4, 8, lighten(under, 0.1)); set(4, 4, 8, lighten(under, 0.1));
      box(2, 2, 4, 4, 3, 8, darken(p.shirt, 0.12)); box(5, 5, 4, 4, 3, 8, darken(p.shirt, 0.12)); for (const z of [5, 6]) { set(2, 4, z, white); set(5, 4, z, white); } break;
    case 'blazer':
      box(1, 2, 4, 4, 3, 8, jacket); box(5, 6, 4, 4, 3, 8, jacket); box(1, 1, 1, 3, 3, 8, jacket); box(6, 6, 1, 3, 3, 8, jacket); box(1, 6, 1, 1, 3, 8, jacket);
      box(3, 4, 4, 4, 3, 8, under); set(2, 4, 8, lighten(jacket, 0.18)); set(5, 4, 8, lighten(jacket, 0.18)); break;
    case 'cardigan':
      box(3, 4, 4, 4, 3, 8, under); for (const z of [4, 6]) { set(2, 4, z, darken(p.shirt, 0.4)); set(5, 4, z, darken(p.shirt, 0.4)); } break;
    case 'flannel':
      box(3, 4, 4, 4, 3, 8, under); box(2, 2, 4, 4, 3, 8, darken(p.shirt, 0.1)); box(5, 5, 4, 4, 3, 8, darken(p.shirt, 0.1)); set(2, 4, 8, lighten(p.shirt, 0.2)); set(5, 4, 8, lighten(p.shirt, 0.2));
      box(1, 6, 1, 1, 8, 8, lighten(p.shirt, 0.12)); break;
    case 'vest':
      box(1, 2, 4, 4, 3, 8, p.shirt); box(5, 6, 4, 4, 3, 8, p.shirt); box(1, 6, 1, 1, 3, 8, p.shirt); box(1, 1, 2, 3, 3, 7, p.shirt); box(6, 6, 2, 3, 3, 7, p.shirt);
      box(3, 4, 4, 4, 3, 8, under); break;
    case 'bomber':
      box(1, 6, 1, 4, 3, 3, darken(p.shirt, 0.25)); box(1, 6, 4, 4, 8, 8, darken(p.shirt, 0.18)); box(1, 6, 1, 1, 8, 8, darken(p.shirt, 0.18)); box(3, 3, 4, 4, 4, 8, '#c9ced9'); break;
    case 'turtleneck': box(3, 4, 1, 4, 9, 9, lighten(p.shirt, 0.12)); break;
    case 'shirt':
      box(2, 5, 4, 4, 8, 8, p.under ? under : lighten(p.shirt, 0.65)); set(3, 4, 8, p.skin); set(4, 4, 8, p.skin);
      box(3, 3, 4, 4, 3, 7, darken(p.shirt, 0.16)); for (const z of [4, 6]) set(3, 4, z, white); break;
    case 'polo':
      set(2, 4, 8, p.under ? under : lighten(p.shirt, 0.6)); set(5, 4, 8, p.under ? under : lighten(p.shirt, 0.6));
      box(1, 6, 1, 1, 8, 8, p.under ? under : lighten(p.shirt, 0.6)); box(3, 4, 4, 4, 7, 8, darken(p.shirt, 0.16)); set(3, 4, 7, white); break;
    case 'vneck':
      set(3, 4, 8, under); set(4, 4, 8, under); set(3, 4, 7, under); box(2, 2, 4, 4, 8, 8, darken(p.shirt, 0.12)); box(5, 5, 4, 4, 8, 8, darken(p.shirt, 0.12)); break;
    case 'sweater':
      box(1, 6, 1, 4, 3, 3, lighten(p.shirt, 0.2)); box(1, 6, 4, 4, 8, 8, lighten(p.shirt, 0.2)); box(1, 6, 1, 1, 8, 8, lighten(p.shirt, 0.2)); set(3, 4, 8, under); set(4, 4, 8, under); break;
    case 'labcoat':
      box(1, 6, 1, 4, walking ? 2 : 1, 8, coat); box(3, 4, 4, 4, 3, 8, p.shirt); box(1, 6, 4, 4, 8, 8, coat); set(3, 4, 8, p.skin); set(4, 4, 8, p.skin);
      box(5, 5, 4, 4, 4, 4, '#c9d0de'); break;
    case 'apron':
      box(2, 5, 4, 4, 3, 7, canvas); box(3, 4, 4, 4, 3, 4, darken(canvas, 0.16)); set(2, 4, 8, canvas); set(5, 4, 8, canvas); set(1, 4, 5, darken(canvas, 0.2)); set(6, 4, 5, darken(canvas, 0.2)); break;
    case 'trackjacket':
      for (const y of [1, 4]) box(2, 5, y, y, 3, 8, under);
      box(1, 1, 4, 4, 3, 7, red); box(6, 6, 4, 4, 3, 7, red);
      box(4, 4, 4, 4, 3, 8, darken(p.shirt, 0.18)); box(2, 5, 1, 4, 9, 9, under); box(3, 4, 2, 3, 9, 9, p.skin); break;
    case 'overalls':
      box(2, 5, 4, 4, 3, 6, pants); box(1, 6, 1, 1, 3, 6, pants); box(1, 1, 1, 4, 3, 4, pants); box(6, 6, 1, 4, 3, 4, pants);
      box(2, 2, 4, 4, 7, 8, pants); box(5, 5, 4, 4, 7, 8, pants); box(2, 2, 1, 1, 7, 8, pants); box(5, 5, 1, 1, 7, 8, pants);
      set(2, 4, 7, gold); set(5, 4, 7, gold); break;
    default: break;
  }
  if (has('tie')) { const tc = ac('tie', red); box(3, 4, 4, 4, 3, 8, tc); box(3, 4, 5, 5, 3, 7, tc); box(3, 4, 5, 5, 7, 7, darken(tc, 0.22)); }
  if (has('bowtie')) { const bt = ac('bowtie', red); box(2, 5, 4, 4, 8, 8, bt); set(3, 4, 8, darken(bt, 0.3)); set(4, 4, 8, darken(bt, 0.3)); box(2, 5, 5, 5, 8, 8, bt); set(3, 5, 8, darken(bt, 0.3)); set(4, 5, 8, darken(bt, 0.3)); }
  if (has('scarf')) { const sc = ac('scarf', red); box(1, 6, 1, 4, 8, 8, sc); box(3, 4, 2, 3, 9, 9, sc); box(5, 5, 4, 4, 4, 7, sc); box(5, 5, 5, 5, 4, 7, darken(sc, 0.12)); }
  if (has('badge')) { const lc = ac('badge', '#4fb0a6'); set(2, 4, 8, lc); set(5, 4, 8, lc); set(2, 4, 7, lc); set(5, 4, 7, lc); set(3, 4, 6, lc); set(4, 4, 6, lc); box(3, 4, 4, 4, 4, 5, white); box(3, 4, 5, 5, 4, 5, white); set(3, 5, 5, lc); }
  if (has('necklace')) { const nk = ac('necklace', gold); set(2, 4, 8, nk); set(5, 4, 8, nk); set(2, 4, 7, nk); set(5, 4, 7, nk); set(3, 4, 6, nk); set(4, 4, 6, nk); set(3, 4, 5, nk); set(3, 5, 5, nk); set(3, 5, 4, darken(nk, 0.2)); }
  if (has('emblem')) { const em = ac('emblem', red); set(2, 4, 7, lighten(em, 0.55)); set(3, 4, 7, em); set(2, 4, 6, em); set(3, 4, 6, darken(em, 0.18)); }
  if (has('print')) { const pc = ac('print', p.accent || ink); box(3, 4, 4, 4, 4, 6, pc); set(4, 4, 5, p.shirt); }
  if (has('backpack')) { const bp = ac('backpack', '#5a6275'), strap = ac('backpack', '') ? darken(bp, 0.3) : '#3a4156'; box(2, 5, 0, 0, 3, 7, bp); box(1, 1, 0, 0, 4, 6, darken(bp, 0.15)); box(6, 6, 0, 0, 4, 6, darken(bp, 0.15)); box(3, 4, 0, 0, 8, 8, bp); set(2, 4, 8, strap); set(5, 4, 8, strap); set(2, 4, 7, strap); set(5, 4, 7, strap); box(3, 4, 0, 0, 3, 4, darken(bp, 0.2)); box(2, 5, 0, 0, 2, 2, darken(bp, 0.28)); box(2, 2, 0, 0, 5, 6, lighten(bp, 0.12)); box(5, 5, 0, 0, 5, 6, lighten(bp, 0.12)); }

  const skinDk = mixc(p.skin, '#000000', 0.3);
  box(1, 6, hy, 5 + hy, 10 + hz, 15 + hz, p.skin);
  const top = 15 + hz;
  const hairTop = () => hb(1, 6, 0, 5, 15, 15);
  const hairBack = () => { hb(1, 6, 0, 1, 12, 14); hb(1, 1, 0, 2, 13, 14); hb(6, 6, 0, 2, 13, 14); };
  const body = g.map(layer => layer.map(row => row.slice()));
  const stub = mixc(p.hair, p.skin, 0.5), tie = '#c8574a', band = '#b8323a';
  switch (p.style) {
    case 'slick': hairTop(); hairBack(); break;
    case 'part': hairTop(); hairBack(); hb(1, 3, 5, 5, 14, 14); break;
    case 'messy': hairTop(); hairBack(); for (let x = 1; x <= 6; x++) for (let y = 0; y <= 5; y++) if ((x + y) % 2 === 0) hs(x, y, 16); break;
    case 'spiky': hairTop(); hairBack(); for (const [x, y] of [[1, 1], [3, 2], [5, 1], [2, 4], [5, 4]]) { hs(x, y, 16); hs(x, y, 17); } break;
    case 'buzz': hb(1, 6, 0, 5, 15, 15, stub); hb(1, 6, 0, 1, 13, 14, stub); hb(1, 1, 0, 3, 14, 14, stub); hb(6, 6, 0, 3, 14, 14, stub); break;
    case 'bald': break;
    case 'balding': hb(1, 6, 0, 1, 12, 15); hb(1, 1, 0, 4, 12, 14); hb(6, 6, 0, 4, 12, 14); break;
    case 'quiff': hairTop(); hairBack(); hb(2, 5, 3, 5, 16, 16); hb(3, 4, 4, 5, 17, 17); break;
    case 'fringe': hairTop(); hairBack(); hb(1, 6, 5, 5, 13, 14); break;
    case 'curtains': hairTop(); hairBack(); hb(1, 2, 5, 5, 13, 14); hb(5, 6, 5, 5, 13, 14); break;
    case 'curly':
      hairTop(); hairBack(); hb(0, 0, 0, 4, 13, 14); hb(7, 7, 0, 4, 13, 14);
      for (let x = 1; x <= 6; x++) for (let y = 0; y <= 5; y++) if ((x + y) % 2 === 0) hs(x, y, 16);
      for (const x of [1, 3, 4, 6]) hs(x, 5, 14);
      for (const [x, y] of [[2, 1], [5, 2], [3, 4]]) hs(x, y, 17); break;
    case 'bowl': hairTop(); box(1, 6, hy, 5 + hy, 13 + hz, 14 + hz, p.hair); box(2, 5, 5 + hy, 5 + hy, 13 + hz, 13 + hz, p.skin); break;
    case 'afro': box(0, 7, hy, 5 + hy, 13 + hz, top + 1, p.hair); box(1, 6, hy, 5 + hy, top + 2, top + 2, p.hair); box(2, 5, 5 + hy, 5 + hy, 13 + hz, 13 + hz, p.skin); break;
    case 'bob': hairTop(); hb(1, 6, 0, 1, 10, 14); hb(1, 1, 0, 3, 10, 14); hb(6, 6, 0, 3, 10, 14); hb(1, 6, 5, 5, 14, 14); break;
    case 'bobpart': hairTop(); hb(1, 6, 0, 1, 10, 14); hb(1, 1, 0, 3, 10, 14); hb(6, 6, 0, 3, 10, 14); hb(1, 2, 5, 5, 13, 14); hb(5, 6, 5, 5, 13, 14); break;
    case 'mullet': hairTop(); hairBack(); hb(1, 1, 0, 2, 12, 14); hb(6, 6, 0, 2, 12, 14); box(2, 5, 0, 1, 9, 11, p.hair); break;
    case 'shoulder': hairTop(); hairBack(); hb(1, 6, 0, 1, 9, 12); hb(1, 1, 0, 3, 10, 13); hb(6, 6, 0, 3, 10, 13); box(1, 6, 0, 0, 8, 9, p.hair); hb(1, 2, 5, 5, 14, 14); hb(5, 6, 5, 5, 14, 14); break;
    case 'emo': hairTop(); hb(1, 6, 0, 1, 9, 14); hb(1, 1, 0, 5, 9, 14); hb(6, 6, 0, 4, 10, 14); hb(1, 4, 5, 5, 12, 14); hb(1, 2, 5, 5, 11, 11); hb(1, 3, 6, 6, 12, 13); hb(5, 6, 5, 5, 14, 14); break;
    case 'emolong': hairTop(); hairBack(); box(1, 6, hy, 1 + hy, 7, 12 + hz, p.hair); box(1, 1, hy, 5 + hy, 8, 14 + hz, p.hair); box(6, 6, hy, 4 + hy, 8, 12 + hz, p.hair); hb(1, 4, 5, 5, 12, 14); hb(1, 2, 5, 5, 11, 11); hb(1, 3, 6, 6, 12, 13); hb(5, 6, 5, 5, 14, 14); break;
    case 'sidebangs': hairTop(); hb(1, 6, 0, 1, 11, 14); hb(1, 1, 0, 3, 11, 14); hb(6, 6, 0, 3, 11, 14); hb(1, 5, 5, 5, 14, 14); hb(1, 2, 5, 5, 13, 13); break;
    case 'long': hairTop(); hairBack(); box(1, 6, hy, 1 + hy, 8, 12 + hz, p.hair); box(1, 1, hy, 3 + hy, 9, 12 + hz, p.hair); box(6, 6, hy, 3 + hy, 9, 12 + hz, p.hair); break;
    case 'wavy': {
      hairTop(); hairBack(); hb(2, 5, 1, 4, 16, 16); hb(0, 0, 0, 5, 13, 14); hb(7, 7, 0, 5, 13, 14);
      hb(1, 6, 0, 1, 10, 11); hb(1, 1, 0, 3, 10, 12); hb(6, 6, 0, 3, 10, 12); hb(0, 0, 0, 3, 10, 12); hb(7, 7, 0, 3, 10, 12);
      const fill = (x0, x1, y0, y1, z) => { for (let y = y0; y <= y1; y++) for (let x = x0; x <= x1; x++) if (!g[z][y][x]) g[z][y][x] = p.hair; };
      for (let z = 5; z <= 9; z++) fill(1, 6, 0, z === 9 ? 1 : 0, z);
      fill(0, 1, 0, 3, 9); fill(6, 7, 0, 3, 9);
      for (let z = 4; z <= 8; z++) { fill(0, 0, 0, 1, z); fill(7, 7, 0, 1, z); }
      break;
    }
    case 'waist':
      hairTop(); hairBack(); box(1, 6, hy, 1 + hy, 8, 12 + hz, p.hair); box(1, 1, hy, 3 + hy, 9, 12 + hz, p.hair); box(6, 6, hy, 3 + hy, 9, 12 + hz, p.hair);
      box(1, 6, 0, 0, 3, 7, p.hair); box(1, 1, 3, 4, 5, 9, p.hair); box(6, 6, 3, 4, 5, 9, p.hair); break;
    case 'ponytail': hairTop(); hairBack(); hb(3, 4, 0, 1, 8, 12); hb(3, 4, 0, 0, 12, 12, tie); break;
    case 'pigtails': hairTop(); hairBack(); hb(0, 0, 2, 3, 9, 13); hb(7, 7, 2, 3, 9, 13); hb(0, 0, 2, 3, 13, 13, tie); hb(7, 7, 2, 3, 13, 13, tie); break;
    case 'flattop': hairTop(); hairBack(); hb(1, 6, 0, 5, 16, 17); break;
    case 'undercut': hb(1, 6, 0, 5, 15, 15); hb(2, 5, 0, 4, 16, 16); hb(1, 1, 0, 3, 14, 14, stub); hb(6, 6, 0, 3, 14, 14, stub); hb(1, 6, 0, 1, 12, 14, stub); break;
    case 'pixie': hairTop(); hb(1, 6, 0, 1, 12, 14); hb(1, 1, 0, 3, 13, 14); hb(6, 6, 0, 3, 13, 14); hb(1, 3, 5, 5, 13, 14); hb(4, 5, 5, 5, 14, 14); break;
    case 'shaggy': hairTop(); hairBack(); hb(1, 6, 5, 5, 13, 14); hb(1, 1, 0, 5, 11, 14); hb(6, 6, 0, 5, 11, 14); for (let x = 1; x <= 6; x++) for (let y = 0; y <= 5; y++) if ((x + y) % 3 === 0) hs(x, y, 16); break;
    case 'braid': hairTop(); hairBack(); for (let z = 2; z <= 12; z++) for (const x of [3, 4]) hs(x, 0, z, (z + x) % 2 === 0 ? p.hair : lighten(p.hair, 0.16)); hs(3, 0, 1, tie); hs(4, 0, 1, tie); break;
    case 'dreads': hairTop(); hairBack(); for (const x of [1, 2, 4, 5, 6]) for (let z = 6; z <= 12; z++) hs(x, 0, z); for (const x of [1, 6]) for (let z = 8; z <= 12; z++) hs(x, 1, z); hs(1, 2, 9); hs(6, 2, 9); for (const x of [2, 5]) hs(x, 0, 5); break;
    case 'sidepony': hairTop(); hairBack(); hb(6, 7, 1, 2, 12, 14); hb(7, 7, 1, 2, 8, 11); hb(6, 6, 1, 2, 13, 13, tie); break;
    case 'spacebuns': hairTop(); hairBack(); hb(1, 2, 2, 3, 16, 17); hb(5, 6, 2, 3, 16, 17); break;
    case 'bun': hairTop(); hairBack(); box(3, 4, 1 + hy, 2 + hy, top + 1, top + 2, p.hair); break;
    case 'topknot': hairTop(); hairBack(); hb(3, 4, 2, 3, 16, 18); hb(3, 4, 2, 3, 16, 16, tie); break;
    case 'mohawk': hb(1, 6, 0, 5, 15, 15, stub); hb(1, 6, 0, 1, 13, 14, stub); hb(3, 4, 0, 5, 15, 17); hb(3, 4, 0, 1, 12, 14); break;
    case 'beanie': box(1, 6, hy, 5 + hy, 14 + hz, top, p.hair); box(2, 5, 1 + hy, 4 + hy, top + 1, top + 1, lighten(p.hair, 0.2)); box(1, 6, hy, 1 + hy, 12 + hz, 13 + hz, p.hair); break;
    case 'cap': box(1, 6, hy, 5 + hy, 14 + hz, top, p.hair); box(2, 5, 6, 6, 14 + hz, 14 + hz, darken(p.hair, 0.2)); hairBack(); break;
    case 'hood': box(0, 7, hy, 5 + hy, 12 + hz, top + 1, p.hair); box(1, 6, hy, 5 + hy, top + 2, top + 2, p.hair); box(2, 5, 5 + hy, 5 + hy, 11 + hz, 14 + hz, p.skin); box(2, 5, 5 + hy, 5 + hy, 15 + hz, 15 + hz, p.hair); break;
    case 'bandana': hairTop(); hairBack(); hb(1, 6, 0, 5, 15, 15, band); hb(1, 6, 5, 5, 14, 14, band); hb(3, 4, 0, 0, 12, 14, band); break;
    default: break;
  }
  const mixTier = (x, y, z) => { let h = Math.imul(x + 1, 374761393) + Math.imul(y + 1, 668265263) + Math.imul(z + 1, 1274126177); h = Math.imul(h ^ (h >>> 13), 1103515245); h ^= h >>> 16; const r = (h & 255) / 256; return r < 0.14 ? 2 : r < 0.42 ? 1 : 0; };
  const splitTo = (mode, x, y, z, low) => mode === 'lr' ? x < 4 : mode === 'ms' ? x < 3 || x > 4 : mode === 'mixed' ? mixTier(x, y, z) > 0 : z <= low;
  if (p.hair2 && (p.hair_split || 'fb') === 'fb') for (let z = 0; z <= 11 + hz; z++) for (let y = 0; y <= 3; y++) for (let x = 0; x < wd; x++) { if (g[z][y][x] === p.hair) g[z][y][x] = p.hair2; }
  else if (p.hair2) for (let z = 0; z < hd; z++) for (let y = 0; y < dd; y++) for (let x = 0; x < wd; x++) if (g[z][y][x] === p.hair && body[z][y][x] !== p.hair && splitTo(p.hair_split, x, y, z, 0)) g[z][y][x] = p.hair_split === 'mixed' ? [p.hair, mixc(p.hair, p.hair2, 0.33), p.hair2][mixTier(x, y, z)] : p.hair2;
  if (p.style === 'wavy') for (let z = 5; z <= 12; z++) for (let x = 1; x < 7; x++) if ((x + z) % 4 === 0 && (g[z][0][x] === p.hair || g[z][0][x] === p.hair2)) g[z][0][x] = lighten(g[z][0][x], 0.18);
  if (has('headband')) hb(1, 6, 0, 5, 14, 14, ac('headband', '#c8574a'));
  if (has('brows')) { hs(2, 5, 13, p.hair); hs(5, 5, 13, p.hair); }

  const lens = '#e8f0ff';
  if (sleep) { set(2, fy, 12 + hz, skinDk); set(5, fy, 12 + hz, skinDk); }
  else { set(2, fy, 12 + hz, ink); set(5, fy, 12 + hz, ink); }
  const rim = (c, corners) => { for (const x0 of [1, 4]) { set(x0, fp, 12 + hz, c); set(x0 + 2, fp, 12 + hz, c); set(x0 + 1, fp, 13 + hz, c); if (corners) { set(x0, fp, 13 + hz, c); set(x0 + 2, fp, 13 + hz, c); } } };
  const arms = (c) => { for (const x of [0, 7]) box(x, x, fy - 2, fp, 12 + hz, 12 + hz, c); };
  if (has('glasses') && !sleep) { box(1, 6, fy, fy, 12 + hz, 12 + hz, ac('glasses', p.frame || '#2b2f45')); set(2, fy, 12 + hz, lens); set(5, fy, 12 + hz, lens); }
  if (has('round') && !sleep) { const fc = ac('round', p.frame || '#b9893a'); box(1, 6, fy, fy, 12 + hz, 12 + hz, fc); set(2, fy, 12 + hz, lens); set(5, fy, 12 + hz, lens); for (const x of [2, 5]) { set(x, fy, 13 + hz, fc); set(x, fy, 11 + hz, fc); } }
  if (has('shades')) { const sf = ac('shades', p.frame || '#161824'); box(1, 6, fy, fy, 12 + hz, 13 + hz, sf); set(2, fy, 13 + hz, '#3a4260'); set(5, fy, 13 + hz, '#3a4260'); }
  const stache = has('mustache');
  if (!stache && (pose === 'done0' || pose === 'done1')) box(2, 5, fy, fy, 11 + hz, 11 + hz, '#c8574a');
  else if (!stache && !sleep) box(3, 4, fy, fy, 11 + hz, 11 + hz, '#a8574a');
  if (pose === 'freeze') { set(2, fy, 13 + hz, darken(p.hair, 0.2)); set(5, fy, 13 + hz, darken(p.hair, 0.2)); set(3, fy, 11 + hz, skinDk); set(4, fy, 11 + hz, skinDk); }
  if (has('freckles')) { const fr = mixc(p.skin, '#8a4a2a', 0.38); set(1, fy, 11 + hz, fr); set(6, fy, 11 + hz, fr); set(2, fy, 10 + hz, fr); set(5, fy, 10 + hz, fr); }
  if (has('stubble')) { const sc = mixc(p.skin, beardC, 0.42); box(1, 6, fy, fy, 10 + hz, 10 + hz, sc); set(1, fy, 11 + hz, sc); set(6, fy, 11 + hz, sc); }
  if (has('sideburns')) { box(1, 1, fy, fy, 11 + hz, 12 + hz, beardC); box(6, 6, fy, fy, 11 + hz, 12 + hz, beardC); }
  if (stache) { box(3, 4, fy, fy, 11 + hz, 11 + hz, beardC); box(3, 4, fp, fp, 11 + hz, 11 + hz, beardC); }
  if (has('goatee')) { box(3, 4, fy, fy, 10 + hz, 10 + hz, beardC); box(3, 4, fp, fp, 10 + hz, 10 + hz, beardC); }
  if (has('beard')) { box(1, 6, fy - 1, fy, 10 + hz, 10 + hz, beardC); box(2, 5, fy, fy, 9 + hz, 9 + hz, beardC); box(2, 5, fp, fp, 9 + hz, 10 + hz, beardC); }
  if (has('longbeard')) { box(1, 6, fy - 1, fy, 9 + hz, 10 + hz, beardC); box(2, 5, fy, fy, 8 + hz, 8 + hz, beardC); box(2, 5, fp, fp, 8 + hz, 10 + hz, beardC); }
  if (p.beard2) for (let z = 8 + hz; z <= 12 + hz; z++) for (let y = fy - 1; y <= fp; y++) for (let x = 0; x < wd; x++) if (g[z][y][x] === beardC && splitTo(p.beard_split || 'lr', x, y, z, 10 + hz)) g[z][y][x] = p.beard_split === 'mixed' ? [beardC, mixc(beardC, p.beard2, 0.33), p.beard2][mixTier(x, y, z)] : p.beard2;
  if (has('headset')) {
    const hc = ac('headset', p.frame || '#222638');
    box(0, 0, 2 + hy, 3 + hy, 11 + hz, 12 + hz, hc); box(7, 7, 2 + hy, 3 + hy, 11 + hz, 12 + hz, hc); set(1, 6, 10 + hz, hc);
    if (has('mic')) { for (const x of [0, 1, 2]) set(x, fy + 1, 10 + hz, hc); set(0, 4 + hy, 10 + hz, hc); set(0, 5 + hy, 10 + hz, hc); set(3, fy + 1, 10 + hz, p.shirt); }
  }
  if (has('headphones')) {
    const hp = ac('headphones', '#2a2d3a');
    box(0, 0, 2 + hy, 4 + hy, 11 + hz, 13 + hz, hp); box(7, 7, 2 + hy, 4 + hy, 11 + hz, 13 + hz, hp);
    box(1, 6, 2 + hy, 3 + hy, top + 1, top + 1, hp); box(0, 0, 3 + hy, 3 + hy, 14 + hz, top + 1, hp); box(7, 7, 3 + hy, 3 + hy, 14 + hz, top + 1, hp);
  }
  if (has('earrings')) { const er = ac('earrings', gold); set(0, 3 + hy, 11 + hz, er); set(7, 3 + hy, 11 + hz, er); }
  const pink = '#f6ae8c';
  if (has('catears')) { const ce = ac('catears', p.hair); for (const [a, b, tip, inner] of [[1, 2, 1, 2], [5, 6, 6, 5]]) { hb(a, b, 2, 3, top + 1, top + 1, ce); hb(tip, tip, 2, 3, top + 2, top + 2, ce); hb(inner, inner, 3, 3, top + 1, top + 1, pink); } }
  if (has('bunnyears')) { const be = ac('bunnyears', p.hair); for (const x of [2, 5]) { hb(x, x, 2, 3, top + 1, top + 3, be); hb(x, x, 3, 3, top + 1, top + 2, pink); } }
  if (has('horns')) { const hn = ac('horns', red); for (const x of [1, 6]) { hb(x, x, 2, 3, top + 1, top + 1, hn); hb(x, x, 2, 3, top + 2, top + 2, lighten(hn, 0.3)); } }
  if (has('halo')) { const hl = ac('halo', gold); hb(2, 5, 1, 1, top + 3, top + 3, hl); hb(2, 5, 4, 4, top + 3, top + 3, hl); hb(2, 2, 2, 3, top + 3, top + 3, hl); hb(5, 5, 2, 3, top + 3, top + 3, hl); }
  if (has('crown')) { const cr = ac('crown', gold); hb(1, 6, 0, 5, top + 1, top + 1, cr); for (const x of [1, 3, 4, 6]) hb(x, x, 0, 5, top + 2, top + 2, cr); hb(3, 4, 2, 3, top + 1, top + 1, red); }
  if (has('antenna')) { hb(3, 3, 2, 2, top + 1, top + 2, '#9aa0ad'); hb(3, 4, 2, 3, top + 3, top + 3, ac('antenna', red)); }
  if (has('partyhat')) { const ph = ac('partyhat', '#d94f8a'); hb(2, 5, 1, 4, top + 1, top + 1, ph); hb(3, 4, 2, 3, top + 2, top + 2, lighten(ph, 0.35)); hb(3, 3, 2, 2, top + 3, top + 3, gold); }
  if (has('tophat')) { const th = ac('tophat', '#1c2030'); hb(0, 7, 0, 5, top + 1, top + 1, th); hb(2, 5, 1, 4, top + 2, top + 3, th); hb(2, 5, 1, 4, top + 2, top + 2, '#b8323a'); }
  if (has('hairbow')) { const hw = ac('hairbow', '#d94f8a'); hb(3, 3, 4, 4, top + 1, top + 2, hw); hb(5, 5, 4, 4, top + 1, top + 2, hw); hb(4, 4, 4, 4, top + 1, top + 1, darken(hw, 0.25)); }
  if (has('flower')) { const fl = ac('flower', '#f0a8c0'); hb(4, 6, 3, 5, top + 1, top + 1, fl); hb(5, 5, 4, 4, top + 1, top + 1, gold); }
  const hoodShell = (gh, gl, fr) => {
    hb(0, 7, 0, 5, 14, 16, gh); hb(1, 6, 0, 1, 9, 13, gh); hb(0, 0, 0, 5, 11, 13, gh); hb(7, 7, 0, 5, 11, 13, gh);
    for (const z of [14, 15, 16]) box(0, 7, fr, fr, z + hz, z + hz, gh);
    box(0, 7, fr, fr, 14 + hz, 14 + hz, gl); box(0, 0, fr, fr, 11 + hz, 13 + hz, gl); box(7, 7, fr, fr, 11 + hz, 13 + hz, gl);
  };
  if (has('girhood')) {
    const gh = ac('girhood', '#7ad82a');
    hoodShell(gh, mixc(gh, '#e4f23c', 0.55), fp);
    box(1, 2, fp, fp, 15 + hz, 16 + hz, white); box(5, 6, fp, fp, 15 + hz, 16 + hz, white);
    set(1, fp, 15 + hz, ink); set(6, fp, 15 + hz, ink); set(3, fp, 14 + hz, ink); set(4, fp, 14 + hz, ink);
    hb(0, 1, 3, 3, 17, 17, ink); hb(0, 0, 3, 3, 16, 16, ink);
    hb(6, 7, 3, 3, 17, 17, ink); hb(7, 7, 3, 3, 18, 18, ink);
  }
  if (has('pikachuhood')) {
    const pk = ac('pikachuhood', '#f6d23a');
    hoodShell(pk, lighten(pk, 0.45), fp);
    set(2, fp, 16 + hz, ink); set(5, fp, 16 + hz, ink); set(3, fp, 15 + hz, ink); set(4, fp, 15 + hz, ink);
    set(1, fp, 15 + hz, '#e0453a'); set(6, fp, 15 + hz, '#e0453a');
    hb(1, 1, 3, 3, 17, 17, pk); hb(1, 1, 3, 3, 18, 18, ink); hb(6, 6, 3, 3, 17, 17, pk); hb(6, 6, 3, 3, 18, 18, ink);
  }
  if (has('strawhat')) {
    const sh = ac('strawhat', '#e0c068');
    hb(0, 7, 0, 6, 14, 14, darken(sh, 0.1)); hb(0, 7, 0, 6, 15, 15, sh); hb(1, 6, 0, 5, 16, 16, '#c8423a'); hb(2, 5, 1, 4, 17, 18, sh);
  }
  if (has('fawkes')) {
    const fk = ac('fawkes', '#f4f1ea');
    box(1, 6, fp, fp, 10 + hz, 14 + hz, fk);
    set(2, fp, 13 + hz, ink); set(5, fp, 13 + hz, ink);
    set(1, fp, 11 + hz, '#e0453a'); set(6, fp, 11 + hz, '#e0453a');
    for (const x of [2, 3, 4, 5]) set(x, fp, 11 + hz, ink);
    set(3, fp, 10 + hz, ink); set(4, fp, 10 + hz, ink);
  }
  if (has('blush')) { const bl = ac('blush', '#f08a9a'); set(1, fy, 11 + hz, bl); set(6, fy, 11 + hz, bl); }
  if (has('eyepatch')) { const ep = ac('eyepatch', ink); set(5, fp, 12 + hz, ep); set(5, fp, 13 + hz, ep); set(4, fp, 12 + hz, ep); set(6, fp, 12 + hz, ep); set(5, fp, 11 + hz, ep); box(1, 6, fy, fy, 14 + hz, 14 + hz, ep); }
  if (has('monocle')) { const mc = ac('monocle', gold); for (const [x, z] of [[4, 12], [6, 12], [5, 13], [5, 11], [4, 13], [6, 13], [4, 11], [6, 11]]) set(x, fp, z + hz, mc); for (const z of [10, 9]) set(6, fp, z + hz, mc); }
  if (has('3d')) { const tf = ac('3d', white); rim(tf, true); arms(tf); set(2, fp, 12 + hz, '#e0525a'); set(5, fp, 12 + hz, '#4fb0e0'); }
  if (has('vr')) { const vc = ac('vr', '#2a2d3a'); box(1, 6, fy, fp, 11 + hz, 13 + hz, vc); box(0, 0, 2 + hy, fy, 12 + hz, 12 + hz, vc); box(7, 7, 2 + hy, fy, 12 + hz, 12 + hz, vc); box(3, 4, fp, fp, 12 + hz, 12 + hz, lighten(vc, 0.45)); box(1, 6, fp, fp, 13 + hz, 13 + hz, lighten(vc, 0.15)); }
  if (has('mask')) { const mk = ac('mask', '#cde4f1'); box(1, 6, fy, fy, 10 + hz, 11 + hz, mk); box(1, 1, fy - 1, fy - 1, 10 + hz, 11 + hz, mk); box(6, 6, fy - 1, fy - 1, 10 + hz, 11 + hz, mk); box(2, 5, fp, fp, 10 + hz, 11 + hz, lighten(mk, 0.3)); }
  if (has('bandaid')) { const bd = ac('bandaid', pink); box(5, 6, fy, fy, 11 + hz, 11 + hz, bd); set(6, fy, 10 + hz, bd); set(5, fy, 12 + hz, bd); set(5, fp, 11 + hz, lighten(bd, 0.4)); set(6, fp, 11 + hz, bd); }
  if (has('cape') || has('scoutcape')) { const cp = has('scoutcape') ? ac('scoutcape', '#4f6b3a') : ac('cape', '#b8323a'); box(1, 6, 0, 0, 2, 9, cp); box(2, 5, 1, 1, 9, 9, cp); box(0, 0, 0, 1, 4, 8, cp); box(7, 7, 0, 1, 4, 8, cp); box(1, 6, 0, 0, 2, 2, darken(cp, 0.2)); set(3, 4, 8, gold); set(4, 4, 8, gold); }
  if (has('scoutcape')) {
    box(0, 0, 0, 1, 9, 9, ac('scoutcape', '#4f6b3a')); box(7, 7, 0, 1, 9, 9, ac('scoutcape', '#4f6b3a'));
    const navy = '#232d6b', wingCells = [[navy, [[1, 2], [1, 2, 3], [1, 2, 3], [1, 2], [2], [5]]], [white, [[5, 6], [4, 5, 6], [4, 5, 6], [3, 4, 5, 6], [3, 4, 5], [2]]]];
    for (const [colour, rows] of wingCells) rows.forEach((cols, i) => { for (const c of cols) set(7 - c, 0, 8 - i, colour); });
  }
  if (has('wings')) { const wg = ac('wings', white); for (const [x0, x1] of [[0, 2], [5, 7]]) { box(x0, x1, 0, 0, 5, 8, wg); box(x0, x0 === 0 ? 1 : 7, 0, 0, 9, 10, wg); box(x0 === 0 ? 0 : 7, x0 === 0 ? 0 : 7, 0, 0, 11, 11, wg); box(x0, x1, 0, 0, 5, 5, darken(wg, 0.12)); const edge = x0 === 0 ? 0 : 7; box(edge, edge, 1, 1, 5, 9, wg); box(edge, edge, 0, 1, 7, 7, darken(wg, 0.12)); } }
  if (has('tail')) { const tl = ac('tail', p.hair); for (const [x, z] of [[3, 3], [4, 3], [5, 3], [5, 4], [5, 5], [5, 6], [6, 6], [6, 7]]) set(x, 0, z, tl); set(6, 0, 7, darken(tl, 0.25)); }
  if (has('pin')) { const pn = ac('pin', gold); for (const [x, z] of [[2, 6], [1, 6], [3, 6], [2, 7], [2, 5]]) set(x, 5, z, pn); }

  const A = pose, k = f ? 1 : 0, sl = sleeve;
  if (A === 'work0' || A === 'work1') {
    box(0, 0, 2, 4, 5, 8, sl); box(7, 7, 2, 4, 5, 8, sl);
    set(0, 5, 6 + k, p.skin); set(1, 5, 6 + k, p.skin); set(6, 5, 7 - k, p.skin); set(7, 5, 7 - k, p.skin);
  } else if (A === 'wave0' || A === 'wave1') {
    box(0, 0, 2, 3, 4, 8, sl); box(0, 0, 2, 3, 3, 3, p.skin);
    box(7, 7, 2, 3, 5, 11, sl); box(7, 7, 2, 3, 12 + k, 13 + k, p.skin);
  } else if (A === 'done0' || A === 'done1') {
    box(0, 0, 2, 3, 5, 10 + k, sl); box(0, 0, 2, 3, 11 + k, 12 + k, p.skin);
    box(7, 7, 2, 3, 5, 11 - k, sl); box(7, 7, 2, 3, 12 - k, 13 - k, p.skin);
  } else if (carrying) {
    for (const x of [0, 7]) { box(x, x, 2, 3, 7, 8, sl); box(x, x, 3, 4, 6, 6, sl); box(x, x, 4, 4, 5, 5, sl); }
    box(0, 1, 5, 5, 5, 5, p.skin); box(6, 7, 5, 5, 5, 5, p.skin);
    box(2, 5, 5, 5, 4, 6, '#e3c48a'); box(4, 5, 5, 5, 6, 6, '#f4f1ea');
  } else if (walking) {
    for (const [x, d] of [[0, -stride], [7, stride]]) {
      box(x, x, 2, 3, 7, 8, sl); box(x, x, 2 + d, 3 + d, 5, 6, sl); box(x, x, 2 + 2 * d, 3 + 2 * d, 4, 4, sl); box(x, x, 2 + 2 * d, 3 + 2 * d, 3, 3, p.skin);
    }
  } else if (A === 'sleep') {
    box(0, 0, 2, 4, 5, 8, sl); box(7, 7, 2, 4, 5, 8, sl); box(2, 5, 5, 5, 5, 6, sl); box(3, 4, 5, 5, 7, 7, p.skin);
  } else {
    box(0, 0, 2, 3, 4, 8, sl); box(7, 7, 2, 3, 4, 8, sl); box(0, 0, 2, 3, 3, 3, p.skin); box(7, 7, 2, 3, 3, 3, p.skin);
  }
  if (outfit === 'trackjacket') {
    const cuff = darken(p.shirt, 0.18), at = (x, y, z) => x >= 0 && x < wd && y >= 0 && y < dd && z >= 0 && z < hd && g[z][y][x] === p.skin;
    for (let z = 0; z < hd; z++) for (let y = 0; y < dd; y++) for (let x = 0; x < wd; x++) {
      if (g[z][y][x] !== armMark) continue;
      g[z][y][x] = at(x, y + 1, z) || at(x, y - 1, z) || at(x, y, z + 1) || at(x, y, z - 1) ? cuff : z === 8 ? red : p.shirt;
    }
  }
  const wc = ac('watch', '#3a4156');
  const isHair = c => p.style === 'wavy' && (c === p.hair || c === p.hair2);
  if (has('watch') && carrying) { if (g[5][4][0] !== p.skin && !isHair(g[5][4][0])) g[5][4][0] = wc; } else if (has('watch') && walking) { for (const y of [2 - 2 * stride, 3 - 2 * stride]) if (g[4][y][0] !== p.skin && !isHair(g[4][y][0])) g[4][y][0] = wc; } else if (has('watch')) for (let y = 2; y <= 4; y++) for (let z = 0; z < 9; z++) if (g[z][y][0] && g[z][y][0] !== p.skin && !isHair(g[z][y][0])) { g[z][y][0] = wc; break; }
  if (pattern !== 'none') {
    const main = outfit === 'blazer' ? jacket : p.shirt, second = p.accent || darken(main, 0.4);
    for (let z = 0; z <= 9; z++) for (let y = 0; y < dd; y++) for (let x = 0; x < wd; x++) {
      if (g[z][y][x] !== main) continue;
      if (pattern === 'stripes') { if ((z >> 1) & 1) g[z][y][x] = second; }
      else if (pattern === 'pinstripe') { if (x % 2 === 0) g[z][y][x] = mixc(main, second, 0.55); }
      else if (pattern === 'plaid') { const a = x % 3 === 0, b = z % 3 === 0; if (a && b) g[z][y][x] = mixc(main, second, 0.8); else if (a || b) g[z][y][x] = mixc(main, second, 0.45); }
      else if (pattern === 'checks') { if ((x + z) & 1) g[z][y][x] = mixc(main, second, 0.4); }
    }
  }
  return { wd, dd, hd, vox: g };
}
const bustTop = m => { for (let z = m.hd - 1; z > 16; z--) if (m.vox[z].some(r => r.some(Boolean))) return z; return 16; };
export { LOOK, charVox, bustTop };
