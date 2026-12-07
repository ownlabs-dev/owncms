import { Button } from '@ui-sdk/react/button'
import { Dialog, DialogBackdrop, DialogContent, DialogDescription, DialogTitle } from '@ui-sdk/react/dialog'
import { Field, FieldLabel } from '@ui-sdk/react/field'
import { Input } from '@ui-sdk/react/input'
import { toast } from '@ui-sdk/react/toast'
import { useMutation, wentThrough } from '../../shared/query/index.ts'
import { confirmRecoveryKey } from './api.ts'

type Props = {
  recoveryKey: string | null
  onClose: () => void
}

// The recovery key, shown until someone says it is kept safe. Closing without confirming shows it again
// next time; confirming hides it for good.
export function RecoveryKeyDialog({ recoveryKey, onClose }: Props) {
  const confirm = useMutation({ mutationFn: confirmRecoveryKey, meta: { errorToast: true } })

  async function copy() {
    if (!recoveryKey) return
    try {
      await navigator.clipboard.writeText(recoveryKey)
      toast.success('Recovery key copied.')
    } catch {
      toast.error("Couldn't copy. Select the key and copy it yourself.")
    }
  }

  async function kept() {
    if (await wentThrough(confirm.mutateAsync())) {
      toast.success('The recovery key will not be shown again.')
      onClose()
    }
  }

  return (
    <Dialog
      open={recoveryKey !== null}
      onOpenChange={(next, details) => {
        if (next) return
        if (details.reason === 'outside-press') {
          details.cancel()
          return
        }
        onClose()
      }}
    >
      <DialogBackdrop />
      <DialogContent>
        <div className="dialog-head">
          <DialogTitle>Keep the recovery key safe</DialogTitle>
          <DialogDescription>
            Every backup is locked with this key. Without it nobody can restore them, not even you. Keep it somewhere other
            than this server, such as a password manager. Once you confirm that it is kept safe, it is not shown again.
          </DialogDescription>
        </div>
        <div className="form">
          <Field name="recovery-key">
            <FieldLabel>Recovery key</FieldLabel>
            <Input
              className="backup-key"
              readOnly
              value={recoveryKey ?? ''}
              spellCheck={false}
              autoComplete="off"
              onFocus={(event) => event.currentTarget.select()}
            />
          </Field>
          <div className="form-actions">
            <Button onClick={copy}>Copy key</Button>
            <Button data-variant="solid" disabled={confirm.isPending} onClick={() => void kept()}>
              I've kept it safe
            </Button>
          </div>
        </div>
      </DialogContent>
    </Dialog>
  )
}
