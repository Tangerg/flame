# Completion notifications

This optional client package supplies a `clientEffect` for completion policy and
an installed Notifications settings pane. It has no backend. The Host alone
produces settled root-run facts and owns OS permission, actual delivery and
notification-click navigation. The package chooses focus policy, copy and sound.

Both components read the two preferences from the installation's kept records.
Sound defaults off and system notifications default on, also where a record is
missing or cannot be read. The SDK keeps both components and every window on
the same records.

The settings pane says when this device refuses to read or keep a preference
and offers a retry. Checking permission and previewing a sound report
errors at the affected setting. Each operation clears only its own error.
The system notification switch reflects both the saved preference and the
current OS authorization. An explicit enable action requests authorization in
context. Returning to the window refreshes authorization so system settings
changes appear in the switch.
The preview plays the same completion chime once without enabling it or
sending a notification. It is available when the platform supports Web Audio.

The effect observes the Host's root settlement projection. It stays quiet while
the document has focus and honors each channel's preference. It checks existing
authorization before delivering a system notification for the captured Session.
Locale changes update copy without resubscribing to settled facts. Recorded error
text stays recorded text. The Host namespaces notification IDs by installed
component and returns the opaque Session target when the user opens a notification.
That routing remains available independently of the optional policy.

Withdrawal stops new observations and sends. Accepted authorization requests and
audio work remain joined by the captured component lifetime; a late permission
grant can update the Host's permission projection without starting another send.
Each chime closes its audio context on completion or cancellation, including when
the audio clock is suspended. Playback and release failures keep their causes.

Rebuild the public component SDK and graphical Host together, then select the
current package bytes. Notification preferences appear under General in
Settings.
