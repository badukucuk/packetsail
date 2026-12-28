package splitdns

/*
#cgo LDFLAGS: -framework CoreFoundation -framework SystemConfiguration

#include <CoreFoundation/CoreFoundation.h>
#include <SystemConfiguration/SystemConfiguration.h>
#include <stdlib.h>

static void *register_dns(const char *domains, int port, int *status) {
    SCDynamicStoreRef store = SCDynamicStoreCreate(
        NULL, CFSTR("PacketSail"), NULL, NULL
    );

    if (!store) {
        *status = SCError();
        return NULL;
    }

    CFStringRef names = CFStringCreateWithCString(
        NULL, domains, kCFStringEncodingUTF8
    );

    CFArrayRef matchDomains = names
        ? CFStringCreateArrayBySeparatingStrings(NULL, names, CFSTR(","))
        : NULL;

    const void *address = CFSTR("127.0.0.1");

    CFArrayRef addresses = CFArrayCreate(
        NULL, &address, 1, &kCFTypeArrayCallBacks
    );

    CFNumberRef serverPort = CFNumberCreate(
        NULL, kCFNumberIntType, &port
    );

    // Prevent supplemental domains from becoming DNS search domains.
    int noSearch = 1;

    CFNumberRef searchFlag = CFNumberCreate(
        NULL, kCFNumberIntType, &noSearch
    );

    CFDictionaryRef settings = NULL;
    Boolean added = false;

    if (matchDomains && addresses && serverPort && searchFlag) {
        const void *keys[] = {
            kSCPropNetDNSServerAddresses,
            kSCPropNetDNSServerPort,
            kSCPropNetDNSSupplementalMatchDomains,
            CFSTR("SupplementalMatchDomainsNoSearch")
        };

        const void *values[] = {
            addresses,
            serverPort,
            matchDomains,
            searchFlag
        };

        settings = CFDictionaryCreate(
            NULL, keys, values, 4,
            &kCFTypeDictionaryKeyCallBacks,
            &kCFTypeDictionaryValueCallBacks
        );

        if (settings) {
            // The DNS configuration belongs to this dynamic store session.
            added = SCDynamicStoreAddTemporaryValue(
                store,
                CFSTR("State:/Network/Service/PacketSail/DNS"),
                settings
            );

            if (!added) {
                *status = SCError();
            }
        }
    }

    // Release temporary Core Foundation objects.
    if (settings) CFRelease(settings);
    if (searchFlag) CFRelease(searchFlag);
    if (serverPort) CFRelease(serverPort);
    if (addresses) CFRelease(addresses);
    if (matchDomains) CFRelease(matchDomains);
    if (names) CFRelease(names);

    if (!added) {
        CFRelease(store);
        return NULL;
    }

    return (void *)store;
}

static void unregister_dns(void *store) {
    // Closing the session removes its temporary DNS configuration.
    CFRelease(store);
}
*/
import "C"

import (
	"fmt"
	"strings"
	"unsafe"

	"github.com/badukucuk/packetsail/internal/diagnostic"
)

// Register creates a temporary supplemental DNS configuration.
func Register(port int) (func(), error) {
	names := C.CString(strings.Join(domains, ","))
	defer C.free(unsafe.Pointer(names))

	var status C.int

	store := C.register_dns(names, C.int(port), &status)
	if store == nil {
		return nil, diagnostic.New(fmt.Sprintf("register supplemental DNS: status %d", int(status)))
	}

	return func() {
		C.unregister_dns(store)
	}, nil
}
