import javax.swing.*;
import javax.swing.border.EmptyBorder;
import javax.swing.filechooser.FileNameExtensionFilter;
import java.awt.*;
import java.awt.event.*;
import java.io.*;
import java.nio.charset.StandardCharsets;
import java.nio.file.*;
import java.time.LocalTime;
import java.util.*;
import java.util.List;
import java.util.concurrent.*;

public class PymGrid extends JFrame {
    static final Color bg = new Color(0x050c14);
    static final Color panel = new Color(0x0c1825);
    static final Color white = new Color(0xeff6ff);
    static final Color dim = new Color(0x99adc0);
    static final Color mint = new Color(0x59efbf);
    static final Color active = new Color(0x103c3b);
    static final String[] pages = {"Overview", "Workers", "Jobs", "Scheduler", "Storage", "Network", "PymGrid Play", "Monitoring", "Logs", "Notifications", "Settings"};
    final JPanel content = box(bg, new BorderLayout(12, 12));
    final JPanel side = box(panel, new GridLayout(0, 1, 0, 5));
    final JLabel connection = label("Local mode", mint, 13);
    final JLabel message = label("Ready", dim, 13);
    final JTextField search = new JTextField(18);
    final List<String> history = new ArrayList<>();
    final List<String> archives = new ArrayList<>();
    final List<String[]> workers = new ArrayList<>();
    final List<String[]> jobs = new ArrayList<>();
    final List<String[]> local = new ArrayList<>();
    final Topology graph = new Topology(this::details);
    final JButton submit = button("+   Submit job", this::batch);
    String page = pages[0];
    String token = "";
    String latency = "—";
    String filter = "";
    boolean busy;
    boolean polling;
    boolean connected;
    int epoch;

    static JPanel box(Color c, LayoutManager l) {
        var p = new JPanel(l);
        p.setBackground(c);
        return p;
    }

    static JLabel label(String text, Color color, int size) {
        var l = new JLabel();
        l.putClientProperty("html.disable", true);
        l.setText(text);
        l.setForeground(color);
        l.setFont(new Font(Font.SANS_SERIF, size >= 17 ? Font.BOLD : Font.PLAIN, size));
        return l;
    }

    static JButton button(String text, Runnable click) {
        var b = new JButton(text);
        b.putClientProperty("html.disable", true);
        b.setBackground(new Color(0x142738));
        b.setForeground(white);
        b.setFocusable(true);
        b.setFocusPainted(false);
        b.setBorder(new EmptyBorder(10, 14, 10, 14));
        b.setCursor(Cursor.getPredefinedCursor(Cursor.HAND_CURSOR));
        b.addActionListener((e) -> click.run());
        return b;
    }

    static JPanel flow() {
        return box(bg, new FlowLayout(FlowLayout.LEFT, 8, 4));
    }

    static JPanel card(LayoutManager layout) {
        var p = box(panel, layout);
        p.setBorder(new EmptyBorder(14, 16, 14, 16));
        return p;
    }

    static JScrollPane scroll(Component c) {
        var s = new JScrollPane(c);
        s.setBorder(null);
        s.getViewport().setBackground(bg);
        s.getVerticalScrollBar().setUnitIncrement(22);
        return s;
    }

    void event(String text) {
        history.add(0, LocalTime.now().withNano(0) + "    " + text);
        if (history.size() > 200) history.remove(200);
        message.setText(text);
    }

    PymGrid() {
        super("PymGrid Desktop");
        setDefaultCloseOperation(DO_NOTHING_ON_CLOSE);
        addWindowListener(new WindowAdapter(){

            public void windowClosing(WindowEvent e) {
                if (!busy || JOptionPane.showConfirmDialog(PymGrid.this, "Stop the current operation and exit?", "PymGrid", JOptionPane.YES_NO_OPTION) == 0) System.exit(0);
            }
        });
        var root = box(bg, new BorderLayout());
        setContentPane(root);
        var nav = card(new BorderLayout(0, 18));
        nav.setPreferredSize(new Dimension(195, 600));
        nav.add(label("◇  PymGrid", mint, 23), BorderLayout.NORTH);
        for (String p : pages) {
            var b = button(p, () -> {
                page = p;
                filter = "";
                search.setText("");
                draw();
            });
            b.setHorizontalAlignment(SwingConstants.LEFT);
            side.add(b);
        }
        nav.add(side);
        nav.add(label("COMPUTE   /   v0.2.0", dim, 11), BorderLayout.SOUTH);
        root.add(nav, BorderLayout.WEST);
        var body = box(bg, new BorderLayout(0, 12));
        body.setBorder(new EmptyBorder(12, 20, 12, 20));
        var top = box(bg, new BorderLayout(12, 0));
        var actions = flow();
        actions.add(connection);
        actions.add(button("Connect", this::connect));
        submit.setBackground(mint);
        submit.setForeground(bg);
        actions.add(submit);
        top.add(actions, BorderLayout.EAST);
        search.setBackground(panel);
        search.setForeground(white);
        search.setCaretColor(white);
        search.setBorder(BorderFactory.createTitledBorder("Search workers or job IDs · Enter"));
        search.addActionListener((e) -> {
            filter = search.getText().trim().toLowerCase(Locale.ROOT);
            page = "Overview";
            draw();
        });
        top.add(search);
        body.add(top, BorderLayout.NORTH);
        body.add(content);
        body.add(message, BorderLayout.SOUTH);
        root.add(body);
        setMinimumSize(new Dimension(900, 620));
        setSize(1190, 805);
        setLocationRelativeTo(null);
        event("Ready for local processing. Connect to view cluster activity.");
        draw();
        new javax.swing.Timer(2500, (e) -> refresh()).start();
    }

    void details(String[] w) {
        if (w[2].equals("local")) {
            event(w[1] + " is an on-device processing slot. No cluster connection required.");
            return;
        }
        JOptionPane.showMessageDialog(this, w[1] + "  ·  " + w[2] + "\n" + w[3] + " cores  ·  " + w[4] + " MiB\nHeartbeat " + w[5] + " s ago\n" + (w[6].isEmpty() ? "No assignment" : "Task " + w[6] + "   Attempt " + w[7]), "Worker", JOptionPane.PLAIN_MESSAGE);
    }

    JPanel topology() {
        var p = card(new BorderLayout());
        var line = box(panel, new BorderLayout());
        line.add(label("Cluster topology     ·     Drag to rotate, scroll to zoom", white, 14));
        line.add(button(graph.flat ? "3D" : "2D", () -> {
            graph.flat = !graph.flat;
            draw();
        }), BorderLayout.EAST);
        graph.nodes = visibleWorkers();
        line.setBackground(panel);
        p.add(line, BorderLayout.NORTH);
        p.add(graph);
        return p;
    }

    List<String[]> visibleWorkers() {
        if (!token.isEmpty()) return List.copyOf(workers);
        var list = new ArrayList<String[]>();
        for (int i = 1; i <= Math.min(3, Runtime.getRuntime().availableProcessors()); i++) list.add(new String[]{"W", "local-" + i, "local", "1", "0", "0", "", "0"});
        return list;
    }

    JPanel metrics() {
        int cores = 0;
        int ram = 0;
        int on = 0;
        int queued = 0;
        int running = 0;
        int done = 0;
        for (var w : workers) if (w[2].equals("online")) {
            on++;
            cores += Integer.parseInt(w[3]);
            ram += Integer.parseInt(w[4]);
        }
        var recent = new ArrayList<>(jobs);
        recent.addAll(local);
        for (var j : recent) {
            queued += Integer.parseInt(j[8]);
            if (j[2].equals("running")) running++;
            if (j[2].equals("succeeded")) done++;
        }
        var grid = box(bg, new GridLayout(2, 4, 10, 10));
        String[] labels = {token.isEmpty() ? "Local slots" : "Online workers", "Available CPU", "Contributed RAM", "Local processors", "Queued tasks", "Running jobs", "Completed jobs", "Controller latency"};
        Object[] vals = {token.isEmpty() ? visibleWorkers().size() : on, token.isEmpty() ? "—" : cores + " cores", token.isEmpty() ? "—" : String.format("%.1f GiB", ram / 1024.0), Runtime.getRuntime().availableProcessors(), queued, running, done, latency};
        for (int k = 0; k < 8; k++) {
            var c = card(new BorderLayout(0, 4));
            c.add(label(labels[k], dim, 12), BorderLayout.NORTH);
            c.add(label("" + vals[k], k == 0 ? mint : white, 21));
            grid.add(c);
        }
        return grid;
    }

    JPanel rows() {
        var list = box(bg, new GridLayout(0, 1, 4, 7));
        if (!connected && !page.equals("Jobs")) list.add(label("Connect to a controller for cluster assignments.", dim, 14));
        if (!page.equals("Jobs")) {
            for (var w : visibleWorkers()) {
                if (!w[1].toLowerCase(Locale.ROOT).contains(filter)) continue;
                var line = card(new BorderLayout());
                if (w[2].equals("local")) {
                    line.add(label(w[1] + "    ·    Local processing slot", mint, 14));
                    list.add(line);
                    continue;
                }
                line.add(label(w[1] + "   ·   " + w[2] + "     " + w[3] + " CPU     " + w[4] + " MiB     " + w[5] + " s ago     " + (w[6].isEmpty() ? "Idle" : w[6].substring(0, 8) + "   #" + w[7]), mint, 14));
                line.add(button("Details", () -> details(w)), BorderLayout.EAST);
                list.add(line);
            }
        }
        if (!page.equals("Workers")) {
            var all = new ArrayList<>(local);
            all.addAll(jobs);
            for (var j : all) {
                if (!j[1].contains(filter)) continue;
                var line = card(new BorderLayout(0, 6));
                line.add(label(j[1] + "  ·  " + j[2], white, 14), BorderLayout.NORTH);
                line.add(label(j[3] + " × " + j[4] + "      " + j[6] + " / " + j[5] + " done     " + j[7] + " failed     " + j[9] + " s     " + j[10] + " retries", dim, 13));
                var bar = new JProgressBar(0, Integer.parseInt(j[5]));
                bar.setValue(Integer.parseInt(j[6]));
                bar.setForeground(mint);
                bar.setBackground(bg);
                bar.setPreferredSize(new Dimension(200, 6));
                line.add(bar, BorderLayout.SOUTH);
                list.add(line);
            }
        }
        if (list.getComponentCount() == 0) list.add(label("No matching activity yet.", dim, 14));
        return list;
    }

    void draw() {
        var old = content.getComponentCount() > 1 ? content.getComponent(1) : null;
        int position = old instanceof JScrollPane s ? s.getVerticalScrollBar().getValue() : 0;
        content.removeAll();
        for (var item : side.getComponents()) {
            var button = (JButton) item;
            boolean selected = button.getText().equals(page);
            button.setBackground(selected ? active : panel);
            button.setForeground(selected ? mint : dim);
        }
        content.add(label(page, white, 26), BorderLayout.NORTH);
        var stack = box(bg, new BorderLayout(0, 12));
        switch (page) {
        case "Overview", "Monitoring" -> {
            stack.add(metrics(), BorderLayout.NORTH);
            if (filter.isEmpty() && page.equals("Overview")) stack.add(topology());
            stack.add(rows(), BorderLayout.SOUTH);
        }
        case "Workers", "Jobs", "Scheduler" -> stack.add(rows());
        case "Network" -> stack.add(topology());
        case "Logs", "Notifications" -> {
            var lines = box(bg, new GridLayout(0, 1, 0, 8));
            for (String entry : history) lines.add(label(entry, white, 14));
            stack.add(lines);
        }
        case "Storage" -> {
            var lines = box(bg, new GridLayout(0, 1, 0, 8));
            lines.add(label("Local ZIP files saved this session. Cluster outputs use the pymgrid-results bucket.", dim, 14));
            for (String file : archives) lines.add(button(file, () -> open(file)));
            stack.add(lines);
        }
        case "PymGrid Play" -> {
            var play = card(new GridLayout(0, 1, 0, 12));
            play.add(label("Remote gaming", new Color(0xbda8ff), 22));
            play.add(label("Pair with an owner-approved Sunshine host in Moonlight. Streaming requires a separate installation.", dim, 13));
            play.add(button("Launch Moonlight", this::play));
            stack.add(play);
        }
        case "Settings" -> {
            var prefs = card(new GridLayout(0, 1, 0, 10));
            prefs.add(label("Controller   ·   127.0.0.1:8080    /    Credentials kept in memory", dim, 14));
            prefs.add(button("Connect to controller", this::connect));
            prefs.add(button("Disconnect", () -> {
                epoch++;
                token = "";
                connected = false;
                workers.clear();
                jobs.clear();
                latency = "—";
                connection.setText("Local mode");
                event("Disconnected");
                draw();
            }));
            stack.add(prefs);
        }
        }
        var wrap = box(bg, new BorderLayout());
        wrap.add(stack, BorderLayout.NORTH);
        var s = scroll(wrap);
        content.add(s);
        content.revalidate();
        content.repaint();
        SwingUtilities.invokeLater(() -> s.getVerticalScrollBar().setValue(position));
    }

    void open(String file) {
        try {
            Desktop.getDesktop().open(new File(file).getParentFile());
        } catch (Exception ex) {
            event("Folder unavailable");
        }
    }

    void play() {
        String os = System.getProperty("os.name");
        String cmd = os.startsWith("Windows") ? System.getenv("ProgramFiles") + "\\Moonlight Game Streaming Project\\Moonlight.exe" : os.startsWith("Mac") ? "/Applications/Moonlight.app/Contents/MacOS/Moonlight" : "moonlight";
        try {
            new ProcessBuilder(cmd).start();
            event("Moonlight launched");
        } catch (IOException ex) {
            event("Moonlight not found. Install Moonlight Qt to use Play.");
        }
    }

    static String bridge(String key, List<File> files, String... args) throws Exception {
        Path jar = Path.of(PymGrid.class.getProtectionDomain().getCodeSource().getLocation().toURI());
        var cmd = new ArrayList<String>();
        cmd.add(jar.resolveSibling(System.getProperty("os.name").startsWith("Windows") ? "bridge.exe" : "bridge").toString());
        cmd.addAll(List.of(args));
        var child = new ProcessBuilder(cmd).redirectErrorStream(true).start();
        try (var writer = child.outputWriter(StandardCharsets.UTF_8)) {
            writer.write(key + "\n");
            for (File f : files) writer.write(f.getAbsolutePath() + "\n");
        }
        String response = new String(child.getInputStream().readAllBytes(), StandardCharsets.UTF_8).stripTrailing();
        if (child.waitFor() != 0) throw new IOException(response);
        return response;
    }

    void connect() {
        var field = new JPasswordField(32);
        if (JOptionPane.showConfirmDialog(this, field, "Controller token from .env.api-token", JOptionPane.OK_CANCEL_OPTION) != 0) return;
        String entered = new String(field.getPassword()).trim();
        if (entered.isBlank()) return;
        token = entered;
        epoch++;
        connected = false;
        connection.setText("Connecting…");
        refresh();
    }

    void refresh() {
        if (token.isEmpty() || polling) return;
        polling = true;
        int request = epoch;
        String key = token;
        long start = System.nanoTime();
        CompletableFuture.supplyAsync(() -> {
            try {
                return bridge(key, List.of(), "snapshot");
            } catch (Exception ex) {
                throw new CompletionException(ex);
            }
        }).whenComplete((data,error) -> SwingUtilities.invokeLater(() -> {
            polling = false;
            // A reconnect can finish before this poll returns.
            if (request != epoch) return;
            workers.clear();
            jobs.clear();
            if (error != null) {
                if (connected || !connection.getText().equals("Offline")) event(error.getCause().getMessage());
                connected = false;
                latency = "—";
                connection.setText("Offline");
            } else {
                if (!connected) event("Controller connected");
                connected = true;
                connection.setText("●  Connected");
                latency = (System.nanoTime() - start) / 1000000 + " ms";
                data.lines().forEach((line) -> {
                    var parts = line.split("\t", -1);
                    if (parts.length == 8) workers.add(parts); else if (parts.length == 11) jobs.add(parts);
                });
            }
            draw();
        }));
    }

    void batch() {
        if (busy) return;
        var dialog = new JFileChooser();
        dialog.setMultiSelectionEnabled(true);
        dialog.setFileFilter(new FileNameExtensionFilter("JPEG and PNG", "jpeg", "jpg", "png"));
        if (dialog.showOpenDialog(this) != JFileChooser.APPROVE_OPTION) return;
        var files = List.of(dialog.getSelectedFiles());
        if (files.isEmpty() || files.size() > 100 || files.stream().anyMatch((f) -> f.getAbsolutePath().matches("(?s).*[\\r\\n].*"))) {
            event("Select 1–100 files with single-line names");
            return;
        }
        var width = new JSpinner(new SpinnerNumberModel(800, 1, 8192, 1));
        var height = new JSpinner(new SpinnerNumberModel(600, 1, 8192, 1));
        var cluster = new JCheckBox("Submit to connected cluster", connected);
        cluster.setEnabled(connected);
        Object[] opts = {files.size() + " images · stretch to fit", "Width", width, "Height", height, cluster};
        if (JOptionPane.showConfirmDialog(this, opts, "Output settings", JOptionPane.OK_CANCEL_OPTION) != 0) return;
        int w = (int)width.getValue();
        int h = (int)height.getValue();
        if (w * h > 16000000) {
            event("Maximum output is 16 megapixels");
            return;
        }
        boolean remote = cluster.isSelected();
        String key = token;
        if (!remote) {
            dialog.setMultiSelectionEnabled(false);
            dialog.resetChoosableFileFilters();
            dialog.setSelectedFile(new File("PymGrid-" + System.currentTimeMillis() + ".zip"));
            if (dialog.showSaveDialog(this) != JFileChooser.APPROVE_OPTION) return;
        }
        Path output = remote ? null : dialog.getSelectedFile().toPath().toAbsolutePath().resolveSibling(dialog.getSelectedFile().getName().replaceFirst("(?i)\\.zip$", "") + ".zip");
        if (!remote && Files.exists(output)) {
            event("Choose a new file name to avoid overwriting an archive.");
            return;
        }
        busy = true;
        submit.setEnabled(false);
        event(remote ? "Uploading to cluster…" : "Processing images…");
        var job = new String[]{"J", "local-" + (local.size() + 1), "running", "" + w, "" + h, "" + files.size(), "0", "0", "0", "0", "0"};
        if (!remote) {
            local.add(0, job);
            job[8] = "" + files.size();
        }
        page = "Jobs";
        filter = "";
        search.setText("");
        draw();
        long start = System.nanoTime();
        CompletableFuture.supplyAsync(() -> {
            try {
                if (remote) return bridge(key, files, "submit", "" + w, "" + h);
                Batch.process(files, w, h, output, (n) -> SwingUtilities.invokeLater(() -> {
                    job[6] = "" + n;
                    job[8] = "" + (files.size() - n);
                    message.setText(n + " / " + files.size() + " resized");
                    if (n % 5 == 0) draw();
                }));
                return output.toString();
            } catch (Exception ex) {
                throw new CompletionException(ex);
            }
        }).whenComplete((result,error) -> SwingUtilities.invokeLater(() -> {
            busy = false;
            submit.setEnabled(true);
            job[9] = "" + ((System.nanoTime() - start) / 1000000000);
            if (error != null) {
                job[2] = "failed";
                job[7] = "" + (files.size() - Integer.parseInt(job[6]));
                job[8] = "0";
                event("Failed: " + error.getCause().getMessage());
            } else if (remote) {
                event("Queued " + result);
                refresh();
            } else {
                job[2] = "succeeded";
                archives.add(0, result);
                event("Saved " + result);
            }
            draw();
        }));
    }

    public static void main(String[] args) throws Exception {
        if (args.length == 1 && args[0].equals("--self-test")) {
            if (!bridge("test", List.of(), "check").equals("ready")) throw new IOException("Bridge unavailable");
            Smoke.main(new String[0]);
            return;
        }
        SwingUtilities.invokeLater(() -> {
            UIManager.put("Button.select", active);
            new PymGrid().setVisible(true);
        });
    }
}