// pdfjs-dist ships no types for its worker bundle. It is imported only to be
// handed to pdf.js as globalThis.pdfjsWorker (see pdf-preview-dialog.tsx).
declare module "pdfjs-dist/legacy/build/pdf.worker.min.mjs" {
  export const WorkerMessageHandler: unknown;
}
