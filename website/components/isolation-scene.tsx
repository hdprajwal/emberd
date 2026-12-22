/**
 * The landing hero: sandboxes standing on one host, drawn as stacks of plates
 * after the logo. Every stack carries its own kernel, and every kernel sits on
 * its own KVM boundary (the ember plate). The dashed footprint is a sandbox
 * that has been deleted.
 *
 * Drawn in a 2:1 dimetric projection; x runs down-right, y down-left, z up.
 * Plate colors are CSS variables (`--<material>-top|left|right`) in global.css.
 */
const UNIT = 26;
const HOST = 12;
const PLATE = 4;
const THICK = 0.5;

type Material = 'host' | 'edge' | 'kernel' | 'root' | 'code';

const px = (x: number, y: number, z: number) =>
  [(x - y) * UNIT, (x + y) * (UNIT / 2) - z * UNIT] as const;

const points = (...p: (readonly [number, number])[]) =>
  p.map(([x, y]) => `${x.toFixed(1)},${y.toFixed(1)}`).join(' ');

function Plate({ x, y, z, size = PLATE, h = THICK, m }: {
  x: number;
  y: number;
  z: number;
  size?: number;
  h?: number;
  m: Material;
}) {
  const [x2, y2, t] = [x + size, y + size, z + h];
  return (
    <g>
      <polygon
        points={points(px(x, y2, t), px(x2, y2, t), px(x2, y2, z), px(x, y2, z))}
        fill={`var(--${m}-left)`}
      />
      <polygon
        points={points(px(x2, y2, t), px(x2, y, t), px(x2, y, z), px(x2, y2, z))}
        fill={`var(--${m}-right)`}
      />
      <polygon
        points={points(px(x, y, t), px(x2, y, t), px(x2, y2, t), px(x, y2, t))}
        fill={`var(--${m}-top)`}
      />
    </g>
  );
}

const LAYERS: Material[] = ['edge', 'kernel', 'root', 'code'];

/** One sandbox. `gap` lifts the plates apart to show what is inside. */
function Sandbox({ x, y, gap = 0.12 }: { x: number; y: number; gap?: number }) {
  return (
    <g>
      {LAYERS.map((m, i) => (
        <Plate key={m} x={x} y={y} z={i * (THICK + gap)} m={m} />
      ))}
    </g>
  );
}

const NEAR = 0.8;
const FAR = HOST - NEAR - PLATE;
const OPEN_GAP = 1.3;

/** Label for one plate of the opened-up sandbox, led off its right corner. */
function LayerLabel({ layer, children }: { layer: number; children: string }) {
  const [x, y] = px(NEAR + PLATE, NEAR, layer * (THICK + OPEN_GAP) + THICK / 2);
  return (
    <g>
      <line x1={x + 4} y1={y} x2={x + 28} y2={y} className="scene-lead" />
      <text x={x + 36} y={y} dominantBaseline="central">
        {children}
      </text>
    </g>
  );
}

export function IsolationScene({ className }: { className?: string }) {
  const [codeX, codeY] = px(NEAR + PLATE / 2, NEAR + PLATE / 2, 3 * (THICK + OPEN_GAP) + THICK);
  const [goneX, goneY] = px(FAR + PLATE / 2, FAR + PLATE / 2, 0);
  const [edgeX, edgeY] = px(FAR + PLATE, NEAR + PLATE / 2, THICK / 2);
  const [hostX, hostY] = px(3.2, HOST, -0.45);

  return (
    <svg
      viewBox="-316 -140 632 484"
      role="img"
      aria-label="Three sandboxes standing on one host. Each is a stack of its own code, root filesystem and guest kernel, separated from the host by its own KVM boundary. A dashed outline marks where a fourth sandbox was deleted."
      className={`scene ${className ?? ''}`}
    >
      <Plate x={0} y={0} z={-0.9} size={HOST} h={0.9} m="host" />
      <Sandbox x={NEAR} y={NEAR} gap={OPEN_GAP} />
      <Sandbox x={FAR} y={NEAR} />
      <Sandbox x={NEAR} y={FAR} />
      <polygon
        points={points(
          px(FAR, FAR, 0),
          px(FAR + PLATE, FAR, 0),
          px(FAR + PLATE, FAR + PLATE, 0),
          px(FAR, FAR + PLATE, 0),
        )}
        className="scene-gone"
      />
      <text x={goneX} y={goneY} textAnchor="middle" dominantBaseline="central" className="scene-mute">
        deleted
      </text>

      <text
        transform={`matrix(1 .5 -1 .5 ${codeX} ${codeY})`}
        textAnchor="middle"
        dominantBaseline="central"
        className="scene-code"
      >
        print(6*7)
      </text>

      <LayerLabel layer={3}>your code</LayerLabel>
      <LayerLabel layer={2}>root filesystem</LayerLabel>
      <LayerLabel layer={1}>guest kernel</LayerLabel>

      <line x1={edgeX} y1={edgeY} x2={edgeX} y2={edgeY + 92} className="scene-lead" />
      <text x={edgeX} y={edgeY + 110} textAnchor="middle">
        KVM boundary
      </text>
      <line x1={hostX} y1={hostY} x2={hostX} y2={hostY + 48} className="scene-lead" />
      <text x={hostX} y={hostY + 66} textAnchor="middle">
        your machine
      </text>
    </svg>
  );
}
