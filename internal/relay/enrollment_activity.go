// SPDX-License-Identifier: MIT
// Version: 1.0.0

package relay

import "context"

// UseActivityObserver registers the observer told when an agent asks to join
// or is approved or rejected, which changes the dashboard's pending counts;
// nil disables the notices.
func (s *EnrollmentService) UseActivityObserver(observer ActivityObserver) *EnrollmentService {
	s.activity = observer
	return s
}

// observed tells the observer, when one is set, about change when err is nil,
// and returns err unchanged. A decision that partly failed still notifies,
// because some requests in the group may have changed.
func (s *EnrollmentService) observed(ctx context.Context, change ActivityChange, err error) error {
	if s.activity != nil && (err == nil || change == ActivityEnrollmentDecided) {
		s.activity.ActivityChanged(ctx, change)
	}
	return err
}
