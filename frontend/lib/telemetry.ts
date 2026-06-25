/**
 * Generates a valid W3C traceparent header value.
 * Standard format: version-trace_id-parent_id-trace_flags
 * 
 * - version: '00' (current version)
 * - trace_id: 16-byte random array, represented as a 32-character hexadecimal string.
 * - parent_id: 8-byte random array (span_id), represented as a 16-character hexadecimal string.
 * - trace_flags: '01' (recorded/sampled)
 * 
 * This allows backend services and brokers to link frontend events with subsequent backend spans.
 */
export function generateTraceparent(): string {
  // Helper to generate a random hex string of a specific length using browser crypto APIs when available
  const generateRandomHex = (length: number): string => {
    const bytesNeeded = length / 2;
    const array = new Uint8Array(bytesNeeded);
    
    if (typeof window !== "undefined" && window.crypto && window.crypto.getRandomValues) {
      window.crypto.getRandomValues(array);
    } else {
      // Fallback for environment setup issues or non-browser environments
      for (let i = 0; i < bytesNeeded; i++) {
        array[i] = Math.floor(Math.random() * 256);
      }
    }
    
    return Array.from(array, (byte) => byte.toString(16).padStart(2, "0")).join("");
  };

  const traceId = generateRandomHex(32);
  const spanId = generateRandomHex(16);
  
  return `00-${traceId}-${spanId}-01`;
}
