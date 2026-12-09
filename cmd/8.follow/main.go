package main

// follow FILE should behave like tail -n 0 -F FILE

// in linux tail (-f vs -F across a log rotation)
// -f kept reading the old file (now named app.log.1)
// and silently missed everything written to the new app.log.
// That's how tailing breaks after log rotation in production.

// -F noticed that the name now pointed to a different file,
// reopened it, and kept going.
