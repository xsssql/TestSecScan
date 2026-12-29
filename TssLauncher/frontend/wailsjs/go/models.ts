export namespace main {
	
	export class Component {
	    id: string;
	    name: string;
	    group: string;
	    shell: string;
	    enabled: boolean;
	    exe: string;
	    args: string;
	    workDir: string;
	    env: string[];
	    autoRestart: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Component(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.group = source["group"];
	        this.shell = source["shell"];
	        this.enabled = source["enabled"];
	        this.exe = source["exe"];
	        this.args = source["args"];
	        this.workDir = source["workDir"];
	        this.env = source["env"];
	        this.autoRestart = source["autoRestart"];
	    }
	}
	export class Config {
	    port: number;
	    components: Component[];
	
	    static createFrom(source: any = {}) {
	        return new Config(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.port = source["port"];
	        this.components = this.convertValues(source["components"], Component);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class LogLine {
	    ts: string;
	    text: string;
	
	    static createFrom(source: any = {}) {
	        return new LogLine(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ts = source["ts"];
	        this.text = source["text"];
	    }
	}
	export class StatusRow {
	    id: string;
	    name: string;
	    status: string;
	    pid: number;
	    exitInfo: string;
	    restarts: number;
	
	    static createFrom(source: any = {}) {
	        return new StatusRow(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.status = source["status"];
	        this.pid = source["pid"];
	        this.exitInfo = source["exitInfo"];
	        this.restarts = source["restarts"];
	    }
	}

}

