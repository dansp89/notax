package br.notax.app;

import android.content.Context;
import android.net.Uri;
import android.os.Bundle;
import android.os.CancellationSignal;
import android.os.ParcelFileDescriptor;
import android.print.PageRange;
import android.print.PrintAttributes;
import android.print.PrintDocumentAdapter;
import android.print.PrintDocumentInfo;
import android.print.PrintManager;
import com.getcapacitor.Plugin;
import com.getcapacitor.PluginCall;
import com.getcapacitor.PluginMethod;
import com.getcapacitor.annotation.CapacitorPlugin;
import java.io.File;
import java.io.FileInputStream;
import java.io.FileOutputStream;
import java.io.IOException;

/** Abre a impressão do Android com um PDF já pronto. O WebView não tem window.print(). */
@CapacitorPlugin(name = "PdfPrint")
public class PdfPrintPlugin extends Plugin {

    @PluginMethod
    public void print(PluginCall call) {
        String path = Uri.parse(call.getString("uri", "")).getPath();
        String name = call.getString("name", "nota.pdf");
        if (path == null || !new File(path).isFile()) {
            call.reject("Arquivo não encontrado");
            return;
        }
        getBridge().executeOnMainThread(() -> {
            try {
                PrintManager manager = (PrintManager) getActivity().getSystemService(Context.PRINT_SERVICE);
                PrintAttributes a4 = new PrintAttributes.Builder().setMediaSize(PrintAttributes.MediaSize.ISO_A4).build();
                manager.print(name, new FileAdapter(new File(path), name), a4);
                call.resolve();
            } catch (RuntimeException e) {
                call.reject("Impressão indisponível neste aparelho", e);
            }
        });
    }

    private static class FileAdapter extends PrintDocumentAdapter {

        private final File file;
        private final String name;

        FileAdapter(File file, String name) {
            this.file = file;
            this.name = name;
        }

        @Override
        public void onLayout(PrintAttributes before, PrintAttributes after, CancellationSignal signal, LayoutResultCallback callback, Bundle extras) {
            if (signal.isCanceled()) {
                callback.onLayoutCancelled();
                return;
            }
            PrintDocumentInfo info = new PrintDocumentInfo.Builder(name).setContentType(PrintDocumentInfo.CONTENT_TYPE_DOCUMENT).build();
            callback.onLayoutFinished(info, false); // o PDF é sempre o mesmo
        }

        @Override
        public void onWrite(PageRange[] pages, ParcelFileDescriptor target, CancellationSignal signal, WriteResultCallback callback) {
            new Thread(() -> {
                try (FileInputStream in = new FileInputStream(file); FileOutputStream out = new FileOutputStream(target.getFileDescriptor())) {
                    byte[] buffer = new byte[64 * 1024];
                    for (int n; (n = in.read(buffer)) > 0; ) {
                        if (signal.isCanceled()) {
                            callback.onWriteCancelled();
                            return;
                        }
                        out.write(buffer, 0, n);
                    }
                    callback.onWriteFinished(new PageRange[] { PageRange.ALL_PAGES });
                } catch (IOException e) {
                    callback.onWriteFailed(null);
                }
            }).start();
        }
    }
}
