import { Button } from '@ui-sdk/react/button'
import { Dialog, DialogBackdrop, DialogClose, DialogContent, DialogDescription, DialogTitle } from '@ui-sdk/react/dialog'
import { Field, FieldLabel } from '@ui-sdk/react/field'
import { Input } from '@ui-sdk/react/input'
import { guideHref } from '../../../shared/routing/index.ts'
import { copyText } from '../../../shared/ui/index.ts'

// A webhook's secret, shown once: after it was added, or after a new secret was made.
export function SecretDialog({ name, secret, onClose }: { name: string; secret: string | null; onClose: () => void }) {
  return (
    <Dialog
      open={secret !== null}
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
          <DialogTitle>The secret of {name}</DialogTitle>
          <DialogDescription>
            Copy the secret now and give it to the program that receives the calls. With it, the program can check that a
            call really comes from OwnCMS. It will not be shown again; if you lose it, make a new one.
          </DialogDescription>
        </div>
        <div className="form">
          <Field name="secret">
            <FieldLabel>Secret</FieldLabel>
            <Input readOnly value={secret ?? ''} spellCheck={false} autoComplete="off" onFocus={(event) => event.currentTarget.select()} />
          </Field>
          <p className="muted">
            How the receiving program checks a call is shown in{' '}
            <a href={guideHref('Webhooks', 'checking-that-a-call-comes-from-owncms')} target="_blank" rel="noreferrer noopener">
              the guide<span className="visually-hidden"> (opens in a new tab)</span>
            </a>
            .
          </p>
          <div className="form-actions">
            <Button onClick={() => secret && copyText(secret)}>Copy secret</Button>
            <DialogClose data-variant="solid">I've saved it</DialogClose>
          </div>
        </div>
      </DialogContent>
    </Dialog>
  )
}
