<script lang="ts">
  // One part of the settings of a container. Used by its Properties, and to install one from Docker Hub.
  import { t } from '../../lib/i18n'
  import { browse } from '../../lib/storage'
  import type { AppSetup } from '../../lib/types'
  let { id, part, setup = $bindable(), networks, dir = '' }: { id: number; part: 'network' | 'folders' | 'variables' | 'advanced'; setup: AppSetup; networks: string[]; /** Where folders that begin with a dot are. */ dir?: string } = $props()
  const priorities: [number, string][] = [[256, t`Low`], [0, t`Normal`], [4096, t`High`]]
  const custom = setup.network === 'custom'
  const drop = (list: unknown[], i: number) => list.splice(i, 1)
  const start = (path: string) => (path.startsWith('/') ? path : dir || '/')
</script>

{#snippet remove(list: unknown[], i: number)}<button type="button" class="x" title={t`Remove`} aria-label={t`Remove`} onclick={() => drop(list, i)}>&#215;</button>{/snippet}

{#if part === 'network'}
  <div class="form"><label for="nw{id}">{t`Network:`}</label><select id="nw{id}" bind:value={setup.network}>
    <option value="">{t`Its own`}</option>
    {#each networks as n (n)}<option value={n}>{t`Its own and ${n}`}</option>{/each}
    {#if setup.network && setup.network !== 'custom' && !['host', 'bridge', 'none'].includes(setup.network) && !networks.includes(setup.network)}<option value={setup.network}>{t`Its own and ${setup.network}`}</option>{/if}
    <option value="host">{t`The network of the server (host)`}</option><option value="bridge">{t`Shared with other containers (bridge)`}</option><option value="none">{t`None`}</option>
    {#if custom}<option value="custom">{t`As in the compose file`}</option>{/if}</select></div>
  <div class="rows">
    <div class="heads"><b>{t`Port on the server`}</b><b>{t`Port in the container`}</b></div>
    {#each setup.ports as p, i (p)}
      <div class="line"><input class="grow" type="text" inputmode="numeric" bind:value={p.host} aria-label={t`Port on the server`} disabled={setup.network === 'host'} /><span>&rarr;</span>
        <input class="grow" type="text" inputmode="numeric" bind:value={p.container} aria-label={t`Port in the container`} disabled={setup.network === 'host'} />
        <select bind:value={p.protocol} aria-label={t`Kind`} disabled={setup.network === 'host'}>{#each [...new Set(['tcp', 'udp', p.protocol])] as k (k)}<option value={k}>{k.toUpperCase()}</option>{/each}</select>{@render remove(setup.ports, i)}</div>
    {:else}<p class="muted">{t`No ports. The app can't be reached from outside.`}</p>{/each}
  </div>
  <div><button type="button" disabled={setup.network === 'host'} onclick={() => setup.ports.push({ host: '', container: '', protocol: 'tcp' })}>{t`Add port`}</button></div>
  {#if setup.network === 'host'}<p class="muted">{t`On the network of the server, the app opens its ports by itself.`}</p>{/if}
{:else if part === 'folders'}
  <div class="rows">
    <div class="heads"><b>{t`Folder on the server`}</b><b>{t`Folder in the container`}</b></div>
    {#each setup.volumes as v, i (v)}
      <div class="line folder"><span class="pair grow"><input class="grow" type="text" bind:value={v.source} placeholder="/srv/..." aria-label={t`Folder on the server`} spellcheck="false" /><button type="button" class="x" title={t`Browse...`} aria-label={t`Browse...`} onclick={() => browse((p) => (v.source = p), start(v.source))}>...</button></span>
        <span class="pair grow"><input class="grow" type="text" bind:value={v.target} placeholder="/data" aria-label={t`Folder in the container`} spellcheck="false" /><label class="check" title={t`The app can't change anything in it`}><input type="checkbox" bind:checked={v.readOnly} />{t`Read only`}</label>{@render remove(setup.volumes, i)}</span></div>
    {:else}<p class="muted">{t`No folders.`}</p>{/each}
  </div>
  <div><button type="button" onclick={() => setup.volumes.push({ source: '', target: '', readOnly: false })}>{t`Add folder`}</button></div>
  <p class="muted">{t`What the app keeps outside these folders is lost when it is updated or its settings change. A folder that begins with ./ is in the folder of the app, and a plain name is a Docker volume.`}</p>
{:else if part === 'variables'}
  <div class="rows">
    <div class="heads"><b>{t`Variable`}</b><b>{t`Value`}</b></div>
    {#each setup.env as v, i (v)}
      <div class="line"><input class="grow" type="text" bind:value={v.key} aria-label={t`Variable`} spellcheck="false" autocapitalize="off" /><span>=</span><input class="grow wide" type="text" bind:value={v.value} aria-label={t`Value`} spellcheck="false" autocapitalize="off" />{@render remove(setup.env, i)}</div>
    {:else}<p class="muted">{t`No variables.`}</p>{/each}
  </div>
  <div><button type="button" onclick={() => setup.env.push({ key: '', value: '' })}>{t`Add variable`}</button></div>
{:else}
  <div class="form">
    <label for="im{id}">{t`Docker image:`}</label><input id="im{id}" type="text" bind:value={setup.image} placeholder="nginx:latest" spellcheck="false" />
    <label for="co{id}">{t`Command:`}</label><input id="co{id}" type="text" bind:value={setup.command} placeholder={t`the usual one of the image`} spellcheck="false" />
    <label for="hn{id}">{t`Host name:`}</label><input id="hn{id}" type="text" bind:value={setup.hostname} spellcheck="false" />
    <label for="me{id}">{t`Memory limit:`}</label><span class="row"><input id="me{id}" class="number" type="number" min="0" step="64" bind:value={() => setup.memory || null, (v) => (setup.memory = v ?? 0)} placeholder={t`none`} />MB</span>
    <label for="cp{id}">{t`Processor limit:`}</label><span class="row"><input id="cp{id}" class="number" type="number" min="0" step="0.5" bind:value={() => setup.cpus || null, (v) => (setup.cpus = v ?? 0)} placeholder={t`none`} />{t`cores`}</span>
    <label for="pr{id}">{t`Priority:`}</label><select id="pr{id}" bind:value={setup.shares}>{#each priorities as [n, name] (n)}<option value={n}>{name}</option>{/each}{#if !priorities.some(([n]) => n === setup.shares)}<option value={setup.shares}>{setup.shares}</option>{/if}</select>
    <span class="help">{t`Counts when the processor is busy.`}</span>
    <label for="ca{id}">{t`Capabilities:`}</label><input id="ca{id}" type="text" value={setup.capabilities.join(' ')} onchange={(e) => (setup.capabilities = e.currentTarget.value.split(/[\s,]+/).filter(Boolean))} placeholder="NET_ADMIN" spellcheck="false" autocapitalize="characters" />
    <span></span><label class="check"><input type="checkbox" bind:checked={setup.privileged} />{t`Full access to the server (privileged)`}</label>
  </div>
  <div class="rows">
    <div class="heads"><b>{t`Device on the server`}</b><b>{t`Device in the container`}</b></div>
    {#each setup.devices as v, i (v)}
      <div class="line"><input class="grow" type="text" bind:value={v.host} placeholder="/dev/dri" aria-label={t`Device on the server`} spellcheck="false" /><span>&rarr;</span><input class="grow" type="text" bind:value={v.container} placeholder={v.host} aria-label={t`Device in the container`} spellcheck="false" />{@render remove(setup.devices, i)}</div>
    {:else}<p class="muted">{t`No devices, such as a graphics card or a USB stick.`}</p>{/each}
  </div>
  <div><button type="button" onclick={() => setup.devices.push({ host: '', container: '' })}>{t`Add device`}</button></div>
{/if}

<style>
  .rows { display: flex; flex-direction: column; gap: 5px; margin: 10px 0 8px; }
  .heads { display: grid; grid-template-columns: 1fr 1fr; gap: 10px; padding-right: 60px; font-weight: 400; } .heads b { font-weight: 700; }
  .line, .pair { display: flex; align-items: center; gap: 5px; min-width: 0; } .line input[type='text'] { width: 0; } .wide { flex: 1.6; }
  p { margin: 0; } p.muted { margin-top: 6px; } .rows p.muted { margin: 0; }
  .x { min-width: 22px; padding-left: 0; padding-right: 0; flex: none; } .number { width: 90px; } .check { white-space: nowrap; }
  :global(.w480) .folder { flex-wrap: wrap; } :global(.w480) .folder .pair { flex: 1 0 100%; } :global(.w480) .folder + .folder { margin-top: 6px; }
</style>
