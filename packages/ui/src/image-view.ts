export interface ImageSource {
  readonly src: string;
  readonly alt: string;
  readonly title?: string;
  readonly width?: number;
  readonly height?: number;
}

export interface ImageViewportLabels {
  zoomIn: string;
  zoomOut: string;
  fit: string;
  actualSize: string;
}
