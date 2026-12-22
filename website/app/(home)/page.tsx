import type { ReactNode } from 'react';
import Link from 'next/link';
import { CopyButton } from '@/components/copy-button';
import { IsolationScene } from '@/components/isolation-scene';
import { Logo } from '@/components/logo';
import { gitConfig } from '@/lib/shared';

const GITHUB = `https://github.com/${gitConfig.user}/${gitConfig.repo}`;

/** The one install command. Rendered verbatim and copied verbatim: what the
 *  reader sees is exactly what lands on the clipboard. */
const INSTALL_CMD = 'curl -fsSL https://emberd.hdprajwal.dev/install.sh | sh';

/** One real session, told a call at a time. */
const steps: { name: string; text: string; call: ReactNode; reply: string }[] = [
  {
    name: 'Create',
    text: 'Take a booted microVM from the warm pool. It is ready for code when the call returns.',
    call: 'curl -X POST :7777/sandboxes',
    reply: '{"id":"sb_c1728b82ac4f"}',
  },
  {
    name: 'Exec',
    text: 'Run code inside the guest. You get stdout, stderr and the exit code back.',
    call: (
      <>
        {'curl -X POST :7777/sandboxes/sb_c17…/exec \\\n    -d '}
        <b>{`'{"code":"print(6*7)"}'`}</b>
      </>
    ),
    reply: '{"stdout":"42\\n","stderr":"","exit_code":0}',
  },
  {
    name: 'Delete',
    text: 'Kill the VM and drop its writable layer. Nothing the code wrote is left behind.',
    call: 'curl -X DELETE :7777/sandboxes/sb_c17…',
    reply: '204 No Content',
  },
];

/** Mean time per call across 30 full sessions; see /docs/performance. */
const session = [
  { name: 'create', ms: 0.35 },
  { name: 'first exec', ms: 26 },
  { name: 'delete', ms: 16 },
];

const figures = [
  { value: '15 ms', label: 'to run code in a sandbox that is already warm' },
  { value: '7 MiB', label: 'of host memory for an idle sandbox' },
  { value: '1,371', label: 'full sessions a minute, back to back' },
];

const claims = [
  ['One daemon on one box', 'It runs on your hardware. There is no account to create and nothing to deploy.'],
  ['No network in the sandbox', 'Guests have no network device at all. Even the control channel is vsock, not IP.'],
  ['A read-only base', 'Sandboxes share one immutable image. Each writes to its own memory, which goes when the VM does.'],
];

export default function HomePage() {
  return (
    <>
      <header className="wrap flex h-16 items-center justify-between gap-4">
        <div className="flex items-center gap-8">
          <Link href="/" className="flex items-center gap-2.5 text-[17px] font-semibold">
            <Logo className="h-5 w-auto" />
            emberd
          </Link>
          <nav className="hidden items-center gap-6 sm:flex">
            <Link href="/docs" className="navlink">Docs</Link>
            <Link href="/docs/api-reference" className="navlink">API</Link>
            <Link href="/docs/roadmap" className="navlink">Roadmap</Link>
          </nav>
        </div>
        <div className="flex items-center gap-2.5">
          <a href={GITHUB} className="pill pill-outline max-sm:hidden">GitHub</a>
          <Link href="/docs/getting-started" className="pill pill-primary">Get started</Link>
        </div>
      </header>

      <main className="flex-1">
        <section className="wrap grid items-center gap-x-10 gap-y-12 pb-20 pt-12 lg:grid-cols-[minmax(0,1.1fr)_minmax(0,1fr)] lg:pb-28 lg:pt-14">
          <div className="rise">
            <h1 className="text-[38px] font-semibold leading-[1.05] tracking-[-0.025em] sm:text-[56px]">
              Run agent code in a microVM, not a container.
            </h1>
            <p className="t-body mt-6 max-w-[34rem] text-[17px] leading-[1.6] sm:text-[18px]">
              Every sandbox gets its own kernel behind KVM. Create one, run untrusted code, delete
              it. It all stays on your own Linux machine.
            </p>
            <div className="install mt-9">
              <code>{INSTALL_CMD}</code>
              <CopyButton text={INSTALL_CMD} label="Copy" />
            </div>
            <p className="t-mute mt-4 text-[14px]">
              Pre-alpha. Needs x86_64 Linux with KVM and Go 1.26 or newer.
            </p>
          </div>
          <IsolationScene className="rise mx-auto w-full max-w-[640px]" />
        </section>

        <section className="wrap pb-24 lg:pb-32">
          <div className="flex flex-wrap items-end justify-between gap-x-8 gap-y-3">
            <h2>Three calls, start to finish</h2>
            <Link href="/docs/api-reference" className="textlink">Read the API reference</Link>
          </div>
          <ol className="session mt-10">
            {steps.map((s) => (
              <li key={s.name}>
                <div className="session-text">
                  <h3>{s.name}</h3>
                  <p className="t-body mt-1.5 max-w-[22rem] text-[15px] leading-[1.55]">{s.text}</p>
                </div>
                <pre tabIndex={0} aria-label={`${s.name} request and response`}>
                  <span className="dollar" aria-hidden>$ </span>
                  {s.call}
                  {'\n'}
                  <span className="reply">{s.reply}</span>
                </pre>
              </li>
            ))}
          </ol>
        </section>

        <section className="ember-band">
          <div className="wrap py-16 lg:py-24">
            <h2 className="max-w-[16ch] !text-[36px] sm:!text-[52px]">A whole session takes 43 ms</h2>
            <p className="mt-5 max-w-[36rem] text-[17px] leading-[1.6]">
              That is one VM created, one Python program run, and the VM gone again. Create costs
              almost nothing because the pool boots sandboxes before you ask for them.
            </p>

            <dl className="timeline mt-12">
              {session.map((s) => (
                <div key={s.name} style={{ flexGrow: s.ms }}>
                  <dt>{s.name}</dt>
                  <dd>{s.ms} ms</dd>
                </div>
              ))}
            </dl>

            <dl className="mt-16 grid gap-x-10 gap-y-8 sm:grid-cols-3">
              {figures.map((f) => (
                <div key={f.value} className="flex flex-col-reverse justify-end">
                  <dt className="mt-2 max-w-[17rem] text-[15px] leading-[1.45]">{f.label}</dt>
                  <dd className="text-[36px] font-semibold leading-none tracking-[-0.02em] sm:text-[44px]">
                    {f.value}
                  </dd>
                </div>
              ))}
            </dl>

            <p className="mt-14 max-w-[46rem] text-[14px] leading-[1.6]">
              Measured on an Intel i7-7700HQ in July 2026. The bar shows means over 30 sessions; exec
              time and memory are medians. Python has since been made faster, so these are due an
              update.{' '}
              <Link href="/docs/performance" className="font-medium underline underline-offset-4">
                See the method and every result
              </Link>
            </p>
          </div>
        </section>

        <section className="wrap grid gap-x-10 gap-y-10 py-24 lg:grid-cols-[minmax(0,1fr)_minmax(0,1.05fr)] lg:py-32">
          <h2 className="max-w-[12ch] sm:!text-[44px]">Your code stays on your machine</h2>
          <dl className="claims">
            {claims.map(([title, body]) => (
              <div key={title}>
                <dt className="text-[17px] font-semibold">{title}</dt>
                <dd className="t-body mt-1.5 text-[16px] leading-[1.6]">{body}</dd>
              </div>
            ))}
          </dl>
        </section>

        <section className="closing">
          <div className="wrap flex flex-wrap items-center justify-between gap-x-10 gap-y-7 py-14">
            <h2>Boot your first sandbox</h2>
            <div className="flex items-center gap-3">
              <a href={GITHUB} className="pill pill-outline">View source</a>
              <Link href="/docs/getting-started" className="pill pill-primary">Get started</Link>
            </div>
          </div>
        </section>
      </main>

      <footer className="wrap flex flex-wrap items-center justify-between gap-4 py-8 text-[14px]">
        <span className="t-mute flex items-center gap-2.5">© 2026 emberd</span>
        <nav className="flex flex-wrap items-center gap-x-6 gap-y-2">
          <Link href="/docs" className="footlink">Docs</Link>
          <Link href="/docs/roadmap" className="footlink">Roadmap</Link>
          <Link href="/docs/design-notes" className="footlink">Design notes</Link>
          <a href={GITHUB} className="footlink">GitHub</a>
        </nav>
      </footer>
    </>
  );
}
