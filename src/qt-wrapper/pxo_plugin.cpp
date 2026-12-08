#include <QImage>
#include <QImageIOHandler>
#include <QImageIOPlugin>
#include <QIODevice>
#include <QVariant>

#include <algorithm>
#include <string_view>

#include "libpxo.h"

namespace {

bool hasZipHeader(QIODevice *device)
{
    char header[4];
    return device && device->isReadable() && !device->isSequential()
        && device->peek(header, sizeof(header)) == sizeof(header)
        && std::string_view(header, sizeof(header)) == "PK\x03\x04";
}

struct Input {
    QIODevice *device;
    qint64 start;
    qint64 length;
};

int64_t readAt(void *context, void *buffer, size_t size, int64_t offset)
{
    const auto &input = *static_cast<Input *>(context);
    if (offset < 0 || offset > input.length || !input.device->seek(input.start + offset)) {
        return -1;
    }
    const qint64 limit = std::min<qint64>(size, input.length - offset);
    auto *out = static_cast<char *>(buffer);
    qint64 count = 0;
    while (count < limit) {
        const qint64 n = input.device->read(out + count, limit - count);
        if (n < 0) {
            return -1;
        }
        if (n == 0) {
            break;
        }
        count += n;
    }
    return count;
}

bool isPixelorama(QIODevice *device)
{
    if (!hasZipHeader(device)) {
        return false;
    }
    const qint64 start = device->pos();
    Input input{device, start, device->size() - start};
    const bool recognized = PxoIdentify(readAt, &input, input.length);
    return device->seek(start) && recognized;
}

class PxoHandler final : public QImageIOHandler
{
public:
    bool canRead() const override
    {
        if (m_read) {
            return false;
        }
        if (!m_attempted) {
            m_attempted = true;
            if (hasZipHeader(device())) {
                const qint64 start = device()->pos();
                Input input{device(), start, device()->size() - start};
                const bool decoded = PxoDecode(readAt, &input, input.length, allocate, &m_image);
                if (!device()->seek(start) || !decoded) {
                    m_image = {};
                }
            }
        }
        if (m_image.isNull()) {
            return false;
        }
        setFormat("pxo");
        return true;
    }

    bool supportsOption(ImageOption option) const override
    {
        return option == Size;
    }

    QVariant option(ImageOption option) const override
    {
        if (option == Size) {
            if (!m_read) {
                canRead();
            }
            return m_image.size();
        }
        return {};
    }

    bool read(QImage *image) override
    {
        if (!image || !canRead()) {
            return false;
        }
        *image = m_image;
        m_read = true;
        return true;
    }

private:
    static void *allocate(void *context, int width, int height)
    {
        auto *image = static_cast<QImage *>(context);
        if (!allocateImage(QSize(width, height), QImage::Format_RGBA8888, image)) {
            return nullptr;
        }
        return image->bits();
    }

    mutable QImage m_image;
    mutable bool m_attempted = false;
    bool m_read = false;
};

} // namespace

class PxoPlugin final : public QImageIOPlugin
{
    Q_OBJECT
    Q_PLUGIN_METADATA(IID "org.qt-project.Qt.QImageIOHandlerFactoryInterface" FILE "pxo.json")

public:
    Capabilities capabilities(QIODevice *device, const QByteArray &format) const override
    {
        if (format == "pxo" || (format.isEmpty() && isPixelorama(device))) {
            return CanRead;
        }
        return {};
    }

    QImageIOHandler *create(QIODevice *device, const QByteArray &format) const override
    {
        auto *handler = new PxoHandler;
        handler->setDevice(device);
        handler->setFormat(format);
        return handler;
    }
};

#include "pxo_plugin.moc"
