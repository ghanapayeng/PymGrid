import java.nio.file.*;
import java.awt.image.BufferedImage;
import javax.imageio.ImageIO;
import java.util.List;
import java.util.zip.ZipFile;
import javax.swing.SwingUtilities;

class Smoke {

    public static void main(String[] args) throws Exception {
        Path folder = Files.createTempDirectory("pymgrid-test");
        Path source = folder.resolve("source.png");
        Path zip = folder.resolve("batch.zip");
        try {
            ImageIO.write(new BufferedImage(12, 8, BufferedImage.TYPE_INT_RGB), "png", source.toFile());
            var f = source.toFile();
            Batch.process(List.of(f, f, f, f), 8, 6, zip, n -> {});
            try (var z = new ZipFile(zip.toFile())) {
                var image = ImageIO.read(z.getInputStream(z.getEntry("004.png")));
                if (z.size() != 4 || image.getWidth() != 8 || image.getHeight() != 6) throw new AssertionError();
            }
            if (args.length > 0) SwingUtilities.invokeAndWait(() -> {
                var app = new PymGrid();
                app.setVisible(true);
                for (String name : PymGrid.pages) {
                    app.page = name;
                    app.draw();
                    app.validate();
                    if (app.content.getComponentCount() < 2) throw new AssertionError(name);
                }
                app.dispose();
            });
        } finally {
            Files.deleteIfExists(source);
            Files.deleteIfExists(zip);
            Files.deleteIfExists(folder);
        }
        System.out.println("Native test passed");
        System.exit(0);
    }
}