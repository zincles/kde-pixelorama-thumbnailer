#ifndef PXO_DEVICE_H
#define PXO_DEVICE_H

#include <stddef.h>
#include <stdint.h>

#ifdef __cplusplus
extern "C" {
#endif

typedef int64_t (*PxoReadAtFn)(void *context, void *buffer, size_t size, int64_t offset);
typedef void *(*PxoAllocateFn)(void *context, int width, int height);

int64_t pxo_read_at(PxoReadAtFn read, void *context, void *buffer, size_t size, int64_t offset);
void *pxo_allocate(PxoAllocateFn allocate, void *context, int width, int height);

#ifdef __cplusplus
}
#endif

#endif
