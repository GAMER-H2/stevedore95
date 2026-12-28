<script lang="ts">
  // The picture of a user, or the icon for users.
  import { d } from '../lib/look/scale.svelte'
  import type { User } from '../lib/types'
  import Icon from './Icon.svelte'
  let { user, size = 16 }: { user?: User | null; size?: number } = $props()
</script>

{#if user?.picture}<img class="own" src={user.picture} width={d(size)} height={d(size)} alt="" draggable="false" />{:else}<Icon name="user" {size} />{/if}

<style>
  img { object-fit: cover; flex: none; vertical-align: middle; }
</style>
