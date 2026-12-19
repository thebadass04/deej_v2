// Slider box for deej_v2 and deej, on an ESP32 or a Raspberry Pi Pico.
// Sends the position of every slider, from 0 to 1023: 512|1023|0|77

// The analog pins your sliders are on, from left to right.
const int PINS[] = {32, 33, 34, 35};  // ESP32
// const int PINS[] = {26, 27, 28};   // Raspberry Pi Pico

const int COUNT = sizeof(PINS) / sizeof(PINS[0]);

void setup() {
  Serial.begin(9600);
  analogReadResolution(10);  // 0 to 1023; an ESP32 goes up to 4095 by itself
}

void loop() {
  for (int i = 0; i < COUNT; i++) {
    if (i > 0) Serial.print('|');
    Serial.print(analogRead(PINS[i]));
  }
  Serial.println();
  delay(10);
}
