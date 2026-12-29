<script lang="ts">
  // The name of a user or an agent, which has a box before it.
  let { name, colour, bot }: { name: string; colour?: string; bot?: boolean } = $props()
</script>

<b class="readable" style:color={colour}>{#if bot}<span class="bot">BOT</span>{/if}{name}</b>

<style>
  b { overflow-wrap: anywhere; } .bot { padding: 1px 3px; margin-right: 4px; box-shadow: inset 0 0 0 1px; font-weight: 400; }
</style>
