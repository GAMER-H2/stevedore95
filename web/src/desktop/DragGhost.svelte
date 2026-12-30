<script lang="ts">
  // What is being dragged, next to the pointer.
  import { t } from '../lib/i18n'
  import { drag } from '../lib/windows/drag.svelte'
  import Icon from '../ui/Icon.svelte'
</script>

<div class="drag" style:left="{drag.x}px" style:top="{drag.y}px">
  <span class="pic"><Icon name={drag.items[0]!.icon} size={32} />{#if drag.how === 'copy'}<svg class="px plus" width="11" height="11"><path d="M0 0h11v11H0z" /><path fill="#fff" d="M1 1h9v9H1z" /><path d="M5 3h1v2h2v1H6v2H5V6H3V5h2z" /></svg>{:else if drag.how === 'link'}<span class="arrow"><Icon name="link" size={32} /></span>{/if}</span>
  <span class="name">{drag.items.length === 1 ? drag.items[0]!.title : t`${drag.items.length} items`}</span>
</div>

<style>
  .drag { position: absolute; z-index: 90000; pointer-events: none; width: 82px; margin: 4px 0 0 8px; display: flex; flex-direction: column; align-items: center; gap: 4px; opacity: .75; }
  .pic { position: relative; line-height: 0; } .arrow { position: absolute; left: 0; bottom: 0; } .plus { position: absolute; right: -6px; bottom: -4px; }
  .name { max-width: 100%; padding: 1px 3px; background: var(--select); color: var(--select-text); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
</style>
