import javax.swing.*;
import java.awt.*;
import java.awt.event.*;
import java.util.List;
import java.util.ArrayList;
import java.util.function.Consumer;

final class Topology extends JPanel {
    List<String[]> nodes = List.of();
    final List<Point> hits = new ArrayList<>();
    double angle = -0.4;
    double zoom = 1;
    boolean flat = false;
    int lastX;
    static final Color mint = new Color(0x63f5ca);

    Topology(Consumer<String[]> click) {
        setPreferredSize(new Dimension(540, 315));
        setBackground(new Color(0x091521));
        var mouse = new MouseAdapter(){

            public void mousePressed(MouseEvent e) {
                lastX = e.getX();
            }

            public void mouseDragged(MouseEvent e) {
                angle += (e.getX() - lastX) * 0.01;
                lastX = e.getX();
                repaint();
            }

            public void mouseWheelMoved(MouseWheelEvent e) {
                zoom = Math.max(0.55, Math.min(1.25, zoom - e.getWheelRotation() * 0.06));
                repaint();
            }

            public void mouseClicked(MouseEvent e) {
                for (int i = 0; i < Math.min(nodes.size(), hits.size()); i++) if (hits.get(i).distance(e.getPoint()) < 37) click.accept(nodes.get(i));
            }
        };
        addMouseListener(mouse);
        addMouseMotionListener(mouse);
        addMouseWheelListener(mouse);
        new Timer(60, (e) -> {
            if (isShowing()) repaint();
        }).start();
    }

    protected void paintComponent(Graphics graphics) {
        super.paintComponent(graphics);
        var g = (Graphics2D)graphics.create();
        g.setRenderingHint(RenderingHints.KEY_ANTIALIASING, RenderingHints.VALUE_ANTIALIAS_ON);
        int x = getWidth() / 2;
        int y = getHeight() / 2;
        g.setColor(new Color(0x163239));
        for (int i = 10; i < getWidth(); i += 22) for (int j = 10; j < getHeight(); j += 22) g.fillOval(i, j, 2, 2);
        hits.clear();
        for (int i = 0; i < nodes.size(); i++) {
            double a = angle + 2 * Math.PI * i / nodes.size();
            int u = (int)(x + Math.cos(a) * x * 0.68 * zoom);
            int v = (int)(y + Math.sin(a) * y * 0.61 * zoom);
            hits.add(new Point(u, v));
            boolean online = !nodes.get(i)[2].equals("offline");
            g.setColor(online ? new Color(0x239984) : Color.GRAY);
            g.drawLine(x, y, u, v);
            if (online) {
                double t = (System.currentTimeMillis() % 1800) / 1800.0;
                g.setColor(mint);
                g.fillOval((int)(x + (u - x) * t) - 3, (int)(y + (v - y) * t) - 3, 6, 6);
            }
        }
        box(g, x, y, 35, !nodes.isEmpty() && nodes.get(0)[2].equals("local") ? "This computer" : "Controller", true);
        for (int i = 0; i < hits.size(); i++) {
            var p = hits.get(i);
            box(g, p.x, p.y, 23, nodes.get(i)[1], !nodes.get(i)[2].equals("offline"));
        }
        g.dispose();
    }

    void box(Graphics2D g, int x, int y, int r, String name, boolean online) {
        Color c = online ? mint : Color.GRAY;
        g.setColor(new Color(38, 236, 195, 16));
        g.fillOval(x - r - 12, y - r - 12, r * 2 + 24, r * 2 + 24);
        g.setColor(new Color(0x163847));
        g.fillRoundRect(x - r, y - r / 2, 2 * r, r + 12, 8, 8);
        if (!flat) {
            g.setColor(new Color(0x0c202d));
            g.fillPolygon(new int[]{x, x + r, x + r, x}, new int[]{y, y - r / 2, y + r / 2 + 12, y + r + 12}, 4);
            var top = new Polygon(new int[]{x - r, x, x + r, x}, new int[]{y - r / 2, y - r, y - r / 2, y}, 4);
            g.setPaint(new GradientPaint(x - r, y - r, c, x + r, y, new Color(0x14516a)));
            g.fill(top);
            g.setColor(c);
            g.draw(top);
        }
        g.setColor(c);
        for (int k = 0; k < 3; k++) g.fillOval(x - r + 4 + k * 6, y + 5, 4, 4);
        g.setColor(Color.WHITE);
        g.drawString(name, x - g.getFontMetrics().stringWidth(name) / 2, y + r + 25);
    }
}