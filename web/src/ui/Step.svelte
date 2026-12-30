<script lang="ts">
  // The Back and Forward buttons of a toolbar.
  import { t } from '../lib/i18n'
  import Icon from './Icon.svelte'
  let { back, forward, go, labels = [t`Back`, t`Forward`] }: { /** Whether there is something that way. */ back: boolean; forward: boolean; go: (back: boolean) => void; labels?: [string, string] } = $props()
</script>

<button class="tool" disabled={!back} onclick={() => go(true)}><Icon name="back" />{labels[0]}</button>
<button class="tool" disabled={!forward} onclick={() => go(false)}><Icon name="forward" />{labels[1]}</button>
