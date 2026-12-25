package operation

import "context"

// InvokeDeferred records what is left to do before it is attempted, so the same
// key settles that work after an interruption instead of preparing it again.
// An outcome that is already known when it is prepared leaves nothing to settle.
func (r *Replay) InvokeDeferred(
	ctx context.Context,
	key, fingerprint string,
	owner SettlementOwner,
	admit ReplayAdmission,
	prepare func() (settlement, outcome []byte, err error),
	settle func(settlement []byte, recovering bool) ([]byte, error),
) ([]byte, error) {
	record, recovering, err := r.store.Lookup(ctx, key, fingerprint)
	if err != nil {
		return nil, err
	}
	if !recovering {
		if err := admit.check(ctx); err != nil {
			return nil, err
		}
		settlement, outcome, err := prepare()
		if err != nil {
			return nil, err
		}
		if len(outcome) != 0 {
			payload, _, err := r.commitOutcome(ctx, key, fingerprint, func(context.Context) ([]byte, error) { return outcome, nil })
			return payload, err
		}
		claimed := false
		record, claimed, err = r.store.Claim(ctx, ReplayClaim{Key: key, Fingerprint: fingerprint}, owner, settlement)
		if err != nil {
			return nil, err
		}
		recovering = !claimed
	}
	if record.Settled() {
		return settledPayload(record)
	}
	record.Payload, err = settle(record.Settlement, recovering)
	if err != nil {
		return nil, err
	}
	return r.finishRecord(ctx, record)
}
