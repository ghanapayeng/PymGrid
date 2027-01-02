import java.io.*;
import java.awt.image.BufferedImage;
import java.nio.file.*;
import java.util.List;
import java.util.concurrent.*;
import java.util.function.IntConsumer;
import java.util.zip.*;
import javax.imageio.*;

final class Batch {

    static void process(List<File> files, int w, int h, Path output, IntConsumer progress) throws Exception {
        if (files.isEmpty() || files.size() > 100 || w < 1 || h < 1 || (long)w * h > 16_000_000)
            throw new IOException("Select 1–100 images and up to 16 megapixels per output.");
        Path temp = Files.createTempFile(output.getParent(), ".pymgrid-", ".tmp");
        var pool = Executors.newFixedThreadPool(Math.min(3, Runtime.getRuntime().availableProcessors()));
        try {
            try (var zip = new ZipOutputStream(new BufferedOutputStream(Files.newOutputStream(temp)))) {
                for (int start = 0; start < files.size(); start += 3) {
                    var group = new java.util.ArrayList<Future<BufferedImage>>();
                    int end = Math.min(start + 3, files.size());
                    for (File file : files.subList(start, end)) {
                        group.add(pool.submit(() -> resize(file, w, h)));
                    }
                    // Write in selection order, even if a later resize finishes first.
                    for (int i = 0; i < group.size(); i++) {
                        BufferedImage img = group.get(i).get();
                        zip.putNextEntry(new ZipEntry(String.format(java.util.Locale.ROOT, "%03d.png", start + i + 1)));
                        ImageIO.write(img, "png", zip);
                        zip.closeEntry();
                        progress.accept(start + i + 1);
                    }
                }
            }
            Files.move(temp, output);
        } finally {
            pool.shutdownNow();
            Files.deleteIfExists(temp);
        }
    }

    static BufferedImage resize(File file, int w, int h) throws IOException {
        try (var stream = ImageIO.createImageInputStream(file)) {
            if (stream == null)
                throw new IOException("Cannot read " + file.getName());
            var readers = ImageIO.getImageReaders(stream);
            if (!readers.hasNext())
                throw new IOException("Invalid image: " + file.getName());
            var reader = readers.next();
            try {
                reader.setInput(stream);
                if (!reader.getFormatName().matches("(?i)png|jpeg|jpg") || (long)reader.getWidth(0) * reader.getHeight(0) > 40_000_000)
                    throw new IOException("Unsupported image or over 40 MP: " + file.getName());
                var image = reader.read(0);
                var out = new BufferedImage(w, h, BufferedImage.TYPE_INT_ARGB);
                var g = out.createGraphics();
                try {
                    g.drawImage(image, 0, 0, w, h, null);
                } finally {
                    g.dispose();
                }
                return out;
            } finally {
                reader.dispose();
            }
        }
    }
}