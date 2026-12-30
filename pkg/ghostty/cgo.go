package ghostty

/*
#cgo CFLAGS: -I${SRCDIR}/../../.deps/ghostty-vt/include -I${SRCDIR} -DGHOSTTY_STATIC
#cgo LDFLAGS: ${SRCDIR}/../../.deps/ghostty-vt/lib/libghostty-vt.a -lm -lpthread
// GHOSTTY_VT_PREFIX is an installer convenience. CGO links the default .deps path.
// To use another prefix, rebuild with matching CGO_CFLAGS and CGO_LDFLAGS.
#include "bridge.h"
#include <stdlib.h>
*/
import "C"
