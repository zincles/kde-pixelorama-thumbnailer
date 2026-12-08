#include "device.h"

int64_t pxo_read_at(PxoReadAtFn read, void *context, void *buffer, size_t size, int64_t offset)
{
    return read(context, buffer, size, offset);
}

void *pxo_allocate(PxoAllocateFn allocate, void *context, int width, int height)
{
    return allocate(context, width, height);
}
