package ghostty

/*
#cgo CFLAGS: -I${SRCDIR}/../../.deps/ghostty-vt/include -I${SRCDIR} -DGHOSTTY_STATIC
#cgo LDFLAGS: ${SRCDIR}/../../.deps/ghostty-vt/lib/libghostty-vt.a -lm -lpthread
#include "bridge.h"
#include <stdlib.h>
*/
import "C"
