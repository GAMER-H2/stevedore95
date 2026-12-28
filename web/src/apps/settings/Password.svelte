<script lang="ts">
  // Your password, in Settings > Accounts.
  import { post, setToken } from '../../lib/api'
  import { alert, showError } from '../../lib/dialogs.svelte'
  import { t } from '../../lib/i18n'
  let { id }: { id: number } = $props()
  let pw = $state({ old: '', password: '', again: '' })
  async function changePassword(e: SubmitEvent) {
    e.preventDefault()
    if (pw.password !== pw.again) return showError(t`The new passwords don't match.`, t`Password`)
    try {
      setToken((await post<{ token: string }>('/password', { old: pw.old, password: pw.password })).token)
      pw = { old: '', password: '', again: '' }
      await alert(t`Your password was changed. Other browsers have been logged off.`, t`Password`)
    } catch (err) {
      showError(err, t`Password`)
    }
  }
</script>

<form onsubmit={changePassword}><fieldset><legend>{t`Change password`}</legend><div class="form">
  <label for="o{id}">{t`Current:`}</label><input id="o{id}" type="password" bind:value={pw.old} autocomplete="current-password" required />
  <label for="w{id}">{t`New:`}</label><input id="w{id}" type="password" bind:value={pw.password} autocomplete="new-password" required />
  <label for="g{id}">{t`Confirm new:`}</label><input id="g{id}" type="password" bind:value={pw.again} autocomplete="new-password" required />
  <span></span><span><button>{t`Change password`}</button></span></div></fieldset></form>
