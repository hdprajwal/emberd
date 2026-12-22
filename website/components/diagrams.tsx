import type { ReactNode } from 'react';

/**
 * Docs diagrams, drawn inline so they follow the docs theme toggle (an <img>
 * SVG can only see the OS preference). Colors come from the `--dg-*` tokens in
 * global.css. Ember marks whatever belongs to, or crosses into, the microVM.
 */
type Tone = 'plain' | 'accent' | 'ghost';

function Box({ x, y, w, h, title, sub, tone = 'plain', mono = false }: {
  x: number;
  y: number;
  w: number;
  h: number;
  title: string;
  sub?: string;
  tone?: Tone;
  mono?: boolean;
}) {
  const cx = x + w / 2;
  const cy = y + h / 2;
  return (
    <g>
      <rect x={x} y={y} width={w} height={h} rx={8} className={`dg-box dg-${tone}`} />
      <text x={cx} y={sub ? cy - 9 : cy} className={mono ? 'dg-title dg-mono' : 'dg-title'}>
        {title}
      </text>
      {sub ? (
        <text x={cx} y={cy + 12} className="dg-sub">
          {sub}
        </text>
      ) : null}
    </g>
  );
}

function Panel({ x, y, w, h, label, accent }: {
  x: number;
  y: number;
  w: number;
  h: number;
  label: string;
  accent?: boolean;
}) {
  return (
    <g>
      <rect x={x} y={y} width={w} height={h} rx={12} className={accent ? 'dg-panel dg-panel-accent' : 'dg-panel'} />
      <text x={x + 16} y={y + 20} className="dg-label" textAnchor="start">
        {label}
      </text>
    </g>
  );
}

function Arrow({ d, accent }: { d: string; accent?: boolean }) {
  return (
    <path
      d={d}
      className={accent ? 'dg-line dg-line-accent' : 'dg-line'}
      markerEnd={`url(#dg-head${accent ? '-accent' : ''})`}
    />
  );
}

function Note({ x, y, children, mono }: { x: number; y: number; children: ReactNode; mono?: boolean }) {
  return (
    <text x={x} y={y} className={mono ? 'dg-note dg-mono' : 'dg-note'}>
      {children}
    </text>
  );
}

const diagrams = {
  overview: {
    height: 270,
    body: (
      <>
        <Panel x={500} y={6} w={254} h={258} label="Firecracker microVM" accent />
        <Box x={6} y={52} w={110} h={72} title="client" />
        <Box x={200} y={52} w={190} h={72} title="emberd daemon" sub="owns sandbox lifecycle" />
        <Box x={522} y={52} w={210} h={72} title="emberd-init" sub="guest PID 1, runs your code" tone="accent" />
        <Box x={200} y={180} w={190} h={62} title="firecracker process" sub="one per sandbox" />
        <Box x={522} y={180} w={210} h={62} title="overlayfs root" sub="squashfs + tmpfs" />
        <Arrow d="M116 88H196" />
        <Arrow d="M390 88H518" accent />
        <Arrow d="M295 124V176" />
        <Arrow d="M627 124V176" />
        <Note x={156} y={74}>HTTP</Note>
        <Note x={445} y={74}>vsock</Note>
      </>
    ),
  },
  'request-flow': {
    height: 410,
    body: (
      <>
        <Panel x={6} y={6} w={420} h={398} label="Host: emberd daemon" />
        <Panel x={540} y={6} w={214} h={398} label="Guest: emberd-init" accent />

        <Box x={24} y={40} w={112} h={42} title="HTTP :7777" />
        <Box x={160} y={40} w={112} h={42} title="api.Server" />
        <Box x={296} y={40} w={112} h={42} title="Manager" />
        <Arrow d="M136 61H156" />
        <Arrow d="M272 61H292" />
        <path d="M352 82V104H32V353" className="dg-line" />
        <Arrow d="M32 153H50" />
        <Arrow d="M32 251H50" />
        <Arrow d="M32 353H50" />

        <Box x={54} y={122} w={354} h={62} title="POST /sandboxes" sub="Create: boot a microVM" mono />
        <Box x={54} y={210} w={354} h={82} title="POST /sandboxes/{id}/exec" sub="Exec: dial vsock, send the request, read the result" mono />
        <Box x={54} y={322} w={354} h={62} title="DELETE /sandboxes/{id}" sub="Delete: SIGTERM the VMM, wait, clean up" mono />

        <Box x={558} y={122} w={178} h={62} title="bootstrap rootfs" sub="overlay + switch_root" tone="accent" />
        <Box x={558} y={210} w={178} h={82} title="listener :1024" sub="runExec, capture output" tone="accent" />
        <Box x={558} y={322} w={178} h={62} title="VM killed" sub="tmpfs discarded" tone="ghost" />

        <Arrow d="M408 153H554" accent />
        <Arrow d="M408 236H554" accent />
        <Arrow d="M558 268H412" accent />
        <Arrow d="M408 353H554" accent />
        <Note x={483} y={140}>KVM boot</Note>
        <Note x={483} y={223}>ExecRequest</Note>
        <Note x={483} y={284}>ExecResult</Note>
        <Note x={483} y={340}>SIGTERM</Note>
      </>
    ),
  },
  'sandbox-lifecycle': {
    height: 176,
    body: (
      <>
        <Box x={6} y={98} w={104} h={64} title="none" tone="ghost" />
        <Box x={302} y={90} w={156} h={80} title="Running" tone="accent" />
        <Box x={650} y={98} w={104} h={64} title="gone" tone="ghost" />
        <Arrow d="M110 130H298" />
        <Arrow d="M458 130H646" />
        <Arrow d="M345 90C325 28 435 28 416 86" accent />
        <Note x={204} y={114} mono>POST /sandboxes</Note>
        <Note x={204} y={148}>boot a microVM</Note>
        <Note x={380} y={14} mono>POST /sandboxes/{'{id}'}/exec</Note>
        <Note x={552} y={114} mono>DELETE /sandboxes/{'{id}'}</Note>
        <Note x={552} y={148}>SIGTERM + cleanup</Note>
      </>
    ),
  },
  'overlay-root': {
    height: 196,
    body: (
      <>
        <Box x={6} y={6} w={262} h={80} title="tmpfs: upper + work" sub="per VM, discarded when it dies" tone="accent" />
        <Box x={6} y={110} w={262} h={80} title="squashfs: lower (/dev/vda)" sub="read-only, shared across sandboxes" />
        <Box x={356} y={63} w={130} h={70} title="overlayfs" sub="merges both" />
        <Box x={604} y={63} w={150} h={70} title="/" sub="writable, per VM" tone="accent" mono />
        <Arrow d="M268 46H312V86H352" />
        <Arrow d="M268 150H312V110H352" />
        <Arrow d="M486 98H600" accent />
        <Note x={543} y={84} mono>switch_root</Note>
      </>
    ),
  },
  'vsock-handshake': {
    height: 340,
    body: (
      <>
        {[90, 380, 670].map((x) => (
          <line key={x} x1={x} y1={50} x2={x} y2={334} className="dg-lifeline" />
        ))}
        <Box x={20} y={6} w={140} h={44} title="host" />
        <Box x={290} y={6} w={180} h={44} title="firecracker vsock.sock" />
        <Box x={600} y={6} w={140} h={44} title="guest :1024" tone="accent" />
        <Arrow d="M90 98H376" />
        <Arrow d="M90 156H666" accent />
        <Arrow d="M670 208H94" accent />
        <Arrow d="M90 266H666" accent />
        <Arrow d="M670 318H94" accent />
        <Note x={235} y={84}>connect to the Unix socket</Note>
        <Note x={380} y={142} mono>CONNECT 1024\n</Note>
        <Note x={380} y={194} mono>OK &lt;hostport&gt;\n</Note>
        <Note x={380} y={252}>ExecRequest: 4-byte length + JSON</Note>
        <Note x={380} y={304}>ExecResult: 4-byte length + JSON</Note>
      </>
    ),
  },
} satisfies Record<string, { height: number; body: ReactNode }>;

/** `alt` is required: it is the accessible name, and the only form of the
 *  diagram that reaches the Markdown and llms.txt versions of a page. */
export function Diagram({ name, alt }: { name: keyof typeof diagrams; alt: string }) {
  const { height, body } = diagrams[name];
  return (
    <div className="dg not-prose" tabIndex={0} role="group" aria-label="Diagram">
      <svg viewBox={`0 0 760 ${height}`} role="img" aria-label={alt}>
        <defs>
          {['', '-accent'].map((tone) => (
            <marker
              key={tone}
              id={`dg-head${tone}`}
              viewBox="0 0 10 10"
              refX="8"
              refY="5"
              markerWidth="7"
              markerHeight="7"
              markerUnits="userSpaceOnUse"
              orient="auto"
            >
              <path d="M0 0L10 5L0 10z" className={`dg-head${tone}`} />
            </marker>
          ))}
        </defs>
        {body}
      </svg>
    </div>
  );
}
