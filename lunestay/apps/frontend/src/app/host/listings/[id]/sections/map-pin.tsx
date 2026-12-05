"use client";

import "leaflet/dist/leaflet.css";

import L from "leaflet";
import { useEffect, useRef } from "react";

/** Nairobi, where a new listing's pin starts. */
export const DEFAULT_CENTER: [number, number] = [-1.2921, 36.8219];

/**
 * A draggable pin on an OpenStreetMap tile layer.
 *
 * No geocoding service: the host knows where their house is better than a
 * geocoder does, and the alternatives either need an account and an API key
 * or ask for contact details in every request. Dropping a pin needs neither.
 *
 * Leaflet is driven imperatively here rather than through react-leaflet, so
 * the map is created once and a re-render never tears it down.
 */
export function MapPin({
  lat,
  lng,
  onMove,
}: {
  lat: number | null;
  lng: number | null;
  onMove: (lat: number, lng: number) => void;
}) {
  const container = useRef<HTMLDivElement>(null);
  const map = useRef<L.Map | null>(null);
  const marker = useRef<L.Marker | null>(null);
  const onMoveRef = useRef(onMove);

  useEffect(() => {
    onMoveRef.current = onMove;
  }, [onMove]);

  useEffect(() => {
    if (!container.current || map.current) return;

    const start: [number, number] = lat !== null && lng !== null ? [lat, lng] : DEFAULT_CENTER;

    const instance = L.map(container.current).setView(start, lat !== null ? 15 : 11);
    L.tileLayer("https://{s}.tile.openstreetmap.org/{z}/{x}/{y}.png", {
      attribution: '&copy; <a href="https://www.openstreetmap.org/copyright">OpenStreetMap</a>',
      maxZoom: 19,
    }).addTo(instance);

    // Leaflet's default marker images are resolved relative to the CSS, which
    // a bundler rewrites; pointing at the CDN copies avoids a broken pin.
    const icon = L.icon({
      iconUrl: "https://unpkg.com/leaflet@1.9.4/dist/images/marker-icon.png",
      iconRetinaUrl: "https://unpkg.com/leaflet@1.9.4/dist/images/marker-icon-2x.png",
      shadowUrl: "https://unpkg.com/leaflet@1.9.4/dist/images/marker-shadow.png",
      iconSize: [25, 41],
      iconAnchor: [12, 41],
    });

    const pin = L.marker(start, { draggable: true, icon }).addTo(instance);
    pin.on("dragend", () => {
      const { lat: newLat, lng: newLng } = pin.getLatLng();
      onMoveRef.current(newLat, newLng);
    });
    instance.on("click", (event: L.LeafletMouseEvent) => {
      pin.setLatLng(event.latlng);
      onMoveRef.current(event.latlng.lat, event.latlng.lng);
    });

    map.current = instance;
    marker.current = pin;

    return () => {
      instance.remove();
      map.current = null;
      marker.current = null;
    };
    // Built once. Later coordinate changes come from this map itself.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  return (
    <div
      ref={container}
      role="application"
      aria-label="Map. Drag the pin to where your place is."
      className="h-72 w-full overflow-hidden rounded-lg border border-border"
    />
  );
}
